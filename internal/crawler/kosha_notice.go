package crawler

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	koshaBoardURL  = "https://www.kosha.or.kr/notification/notice/contruction?bbsId=B2025021400001"
	koshaDetailURL = koshaBoardURL + "&pstNo="
	// koshaSource is the human-readable source label shown in notifications.
	koshaSource = "안전보건공단"

	// koshaBbsID is the board id of 대표홈페이지 공지사항.
	koshaBbsID = "B2025021400001"
	// 보도자료 게시판(2026-12-01 더함). 공지사항과 같은 stdtboard API, 게시판 번호만 다르다.
	koshaPressBbsID     = "B2025021400010"
	koshaPressDetailURL = "https://www.kosha.or.kr/notification/release/press-release?bbsId=" + koshaPressBbsID + "&pstNo="
	koshaPressSource    = "안전보건공단 보도자료"
	// koshaProcessURL is the stdtboard JSON API behind the kosha24 Vue SPA.
	// In 2026-05 KOSHA replaced the server-rendered notice board with a Vue
	// single-page app: the old `.tboard_list_row` DOM and the `koshaTboard`
	// JS global no longer exist, so the previous chromedp WaitVisible scrape
	// hung for its full timeout ("context deadline exceeded"). The SPA loads
	// the list from this endpoint, which we now call directly, no headless
	// Chrome, faster, and immune to future DOM/markup changes.
	koshaProcessURL = "https://www.kosha.or.kr/api/compn24/auth/stdtboard/process.do"
	koshaUserAgent  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/123.0 Safari/537.36"
)

// koshaListReqTemplate is the process.do request payload for serviceId=basicAccess,
// captured from the kosha24 SPA. %s is the bbsId. The SPA submits this JSON as a
// URL-encoded value of the _JSON form field; FetchPosts replicates that encoding.
const koshaListReqTemplate = `{"common":{"frontInfo":{"viewId":"","menuId":"","siteId":""},"frontAuthKey":"","auth":{},"securityInfo":{},"data":{"pagingInfo":null,"whereId":null,"tboard":{"systemCd":"50","channel":"web","bbsId":"%s","bbsGrpId":"","serviceId":"basicAccess"}}},"service":{"info":{"id":"","type":""},"data":{"searchDefaultCndGrid":[{"orPstNm":"","orPstCn":"","curPageCo":1,"recodePageCo":10,"rowsPerPage":10,"pstSeCd":"1200001","atcflCntSrchYn":"Y","artclNoList":[],"pstNoOrder":"Y","isDesc":"Y","sortType":"01","sortOrder":"1","isAddPstCn":"N"}],"searchArtclCndGrid":[]}}}`

// KoshaNoticeCrawler crawls a 안전보건공단 board (공지사항, 보도자료) via the stdtboard JSON API.
type KoshaNoticeCrawler struct {
	BaseCrawler
	bbsID, source, detailURL string
}

func NewKoshaNoticeCrawler() *KoshaNoticeCrawler {
	return &KoshaNoticeCrawler{BaseCrawler{Name: "kosha"}, koshaBbsID, koshaSource, koshaDetailURL}
}

// NewKoshaPressCrawler crawls 안전보건공단 보도자료.
func NewKoshaPressCrawler() *KoshaNoticeCrawler {
	return &KoshaNoticeCrawler{BaseCrawler{Name: "kosha_press"}, koshaPressBbsID, koshaPressSource, koshaPressDetailURL}
}

// koshaProcessResp is the process.do JSON envelope (only the fields we consume).
type koshaProcessResp struct {
	Code     int    `json:"code"`
	Message  string `json:"message"`
	Response struct {
		// TotalNormalCnt is the number of regular (non-sticky) posts. The
		// board's visible "No" of the newest regular post equals this value.
		TotalNormalCnt int `json:"totalNormalCnt"`
		// PstNoGrid carries one entry per row in display order. KOSHA returns
		// sticky notices first (totalCount=1 each) then regular posts
		// (totalCount=totalNormalCnt); both groups restart rnum at 1.
		PstNoGrid []koshaPstNoItem `json:"pstNoGrid"`
		// BbsPstGrid carries post metadata (title) keyed by pstNo.
		BbsPstGrid []koshaBbsPstItem `json:"bbsPstGrid"`
	} `json:"response"`
}

// koshaPstNoItem maps a display row to its pstNo.
type koshaPstNoItem struct {
	Rnum       int    `json:"rnum"`
	PstNo      string `json:"pstNo"`
	TotalCount int    `json:"totalCount"`
}

// koshaBbsPstItem is one post's metadata; PstNm is the title.
type koshaBbsPstItem struct {
	PstNo string `json:"pstNo"`
	PstNm string `json:"pstNm"`
}

func (c *KoshaNoticeCrawler) FetchPosts() ([]Post, error) {
	jsonBody := fmt.Sprintf(koshaListReqTemplate, c.bbsID)
	// The SPA sends `_JSON=encodeURIComponent(json)`; form encoding then
	// escapes it a second time, so the value on the wire is double-encoded.
	form := url.Values{}
	form.Set("_JSON", url.QueryEscape(jsonBody))
	encoded := form.Encode()

	client := &http.Client{Timeout: 20 * time.Second}
	// POST: doWithRetry rebuilds the request each attempt so strings.NewReader
	// gets a fresh (un-consumed) body reader on every retry.
	resp, err := doWithRetry(client, "["+c.Name+"]", func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodPost, koshaProcessURL, strings.NewReader(encoded))
		if err != nil {
			return nil, fmt.Errorf("[%s] build request: %w", c.Name, err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		req.Header.Set("User-Agent", koshaUserAgent)
		req.Header.Set("Accept", "application/json, text/plain, */*")
		return req, nil
	})
	if err != nil {
		return nil, fmt.Errorf("[%s] process.do request: %w", c.Name, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("[%s] read response: %w", c.Name, err)
	}

	var pr koshaProcessResp
	if err := json.Unmarshal(body, &pr); err != nil {
		return nil, fmt.Errorf("[%s] response parse: %w", c.Name, err)
	}
	if pr.Code != 0 {
		return nil, fmt.Errorf("[%s] process.do code=%d msg=%q", c.Name, pr.Code, pr.Message)
	}

	posts := buildKoshaPosts(pr.Response.PstNoGrid, pr.Response.BbsPstGrid,
		pr.Response.TotalNormalCnt, c.source, c.detailURL)
	log.Printf("[%s] %d posts emitted (%d pstNoGrid, %d bbsPstGrid, totalNormal=%d)",
		c.Name, len(posts), len(pr.Response.PstNoGrid), len(pr.Response.BbsPstGrid), pr.Response.TotalNormalCnt)
	return posts, nil
}

// buildKoshaPosts joins the pstNoGrid display order with bbsPstGrid titles. It
// is a pure function so its behavior can be locked in by kosha_notice_test.go.
//
// Mapping rules:
//   - pstNoGrid mixes stickies (totalCount=1) and regular posts
//     (totalCount=totalNormalCnt). Stickies are pinned notices with no
//     sequential number, so they are dropped, matching the pre-SPA crawler,
//     which filtered the DOM's non-numeric "공지" rows.
//   - PostID is the immutable pstNo (2026-09-13). It used to be the board's
//     visible "No" = mainTotal - rnum + 1, but that number shifts down when
//     KOSHA deletes a post, so the next new post reused an already-seen
//     number and was silently dropped. bot_seen still holds those display
//     numbers, so LegacyPostID carries the display number for the adapter's
//     dual-key dedup shim (see source.CrawlerAdapter.Fetch), without it
//     every backlog item would look new and redispatch.
//   - A regular pstNo with no matching title in bbsPstGrid is dropped with a
//     WARN rather than emitted with an empty title.
func buildKoshaPosts(pstNoGrid []koshaPstNoItem, bbsPstGrid []koshaBbsPstItem, totalNormalCnt int, source, detailURL string) []Post {
	titles := make(map[string]string, len(bbsPstGrid))
	for _, b := range bbsPstGrid {
		titles[b.PstNo] = strings.TrimSpace(b.PstNm)
	}

	// mainTotal is the regular group's totalCount. totalNormalCnt is the
	// authoritative value; fall back to the largest totalCount seen in the
	// grid in case the envelope ever omits it.
	mainTotal := totalNormalCnt
	for _, e := range pstNoGrid {
		if e.TotalCount > mainTotal {
			mainTotal = e.TotalCount
		}
	}
	if mainTotal < 1 {
		return nil
	}

	var posts []Post
	for _, e := range pstNoGrid {
		if e.TotalCount != mainTotal {
			continue // sticky / pinned notice, no sequential "No"
		}
		displayNo := mainTotal - e.Rnum + 1
		if displayNo < 1 {
			log.Printf("[kosha] WARN pstNo=%s rnum=%d yields display=%d -- skipping",
				e.PstNo, e.Rnum, displayNo)
			continue
		}
		title, ok := titles[e.PstNo]
		if !ok || title == "" {
			log.Printf("[kosha] WARN pstNo=%s (No%d) missing title in bbsPstGrid -- skipping",
				e.PstNo, displayNo)
			continue
		}
		posts = append(posts, Post{
			PostID:       e.PstNo,
			LegacyPostID: strconv.Itoa(displayNo),
			Title:        title,
			URL:          detailURL + e.PstNo,
			Source:       source,
		})
	}
	return posts
}
