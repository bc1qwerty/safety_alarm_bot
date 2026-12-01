// Package sendrule decides which collected items go out to Telegram/Band.
//
// 2026-12-01 👤: «크롤링은 모두 하되, 텔레그램으로 다 보내면 안 된다». Everything is still
// collected (raw archive → data hub) and pushed to the notification hub (hse.txid.uk reads it);
// only channel delivery is filtered, through the framework's ItemFilter. Items that fail are
// marked seen without being sent, so they do not come back next poll.
//
// The rule is one table per category. When changing it, replay the collected titles
// (sendrule_test.go keeps real examples) rather than guessing: a broad keyword silently
// lets through or drops whole groups.
package sendrule

import "regexp"

var (
	// 산업안전에 관한 말. 고용노동부 공지는 이것이 있어야 보낸다.
	safety = regexp.MustCompile(`산업안전|안전보건|중대재해|산재|산업재해|안전인증|안전검사|산업안전감독관|석면|작업환경|위험성평가|화학물질|물질안전|보호구|건설현장|안전관리|폭염|한파|직업병|사망사고|재해예방`)
	// 행정 공고(사람·돈·절차). 어느 갈래든 이것이 있으면 보내지 않는다.
	admin = regexp.MustCompile(`채용|합격|모집|임용|공개검증|포상|입찰|계약|연구과제|정책연구|공시송달|위원 위촉|임원|비상임|상임이사|직원|인사발령|집합투자|기금 운용|고용허가`)
	// 고용노동부 공지 가운데 훈련·고용 사업 공고(산업안전 낱말이 섞여도 안전 공지가 아니다).
	moelBiz = regexp.MustCompile(`훈련|심사평가|직업능력|일자리|청년|장애인고용|K-디지털|아카데미|폴리텍|자격 등록|자격증|공모전`)
	// 공단 보도자료 가운데 기관 홍보·내부 소식.
	koshaPR = regexp.MustCompile(`청렴|감사(실|인|원)?\b|감사 협력|감사 혁신|옴부즈만|이웃사랑|봉사|기부|나눔|맞손|업무협약|MOU|학회|설명자료|사회공헌|창립|취임|수상`)
)

// Allow reports whether an item of the given category and title goes to the channels,
// and why (for logs).
func Allow(category, title string) (bool, string) {
	switch category {
	case "중대재해 사이렌", "안전보건공단 자료실", "월간 안전보건":
		return true, "늘 보내는 갈래"
	case "고용노동부":
		if admin.MatchString(title) || moelBiz.MatchString(title) {
			return false, "행정·고용 사업 공고"
		}
		if !safety.MatchString(title) {
			return false, "산업안전 낱말 없음"
		}
		return true, "산업안전 공지"
	case "안전보건공단":
		if admin.MatchString(title) {
			return false, "행정 공지"
		}
		return true, "공단 공지"
	case "안전보건공단 보도자료":
		if admin.MatchString(title) || koshaPR.MatchString(title) {
			return false, "기관 홍보·내부 소식"
		}
		return true, "공단 보도자료"
	}
	// 모르는 갈래(새 크롤러)는 보내지 않는다. 규칙을 정한 뒤 여기에 더한다.
	return false, "규칙 없는 갈래"
}
