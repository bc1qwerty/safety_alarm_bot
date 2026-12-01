package sendrule

import (
	"os"
	"testing"
)

func TestExamples(t *testing.T) {
	cases := []struct {
		cat, title string
		want       bool
	}{
		{"중대재해 사이렌", "(261126)중대재해 발생 알림(2)", true},
		{"월간 안전보건", "2026년 월간 안전보건 12월호", true},
		{"고용노동부", "안전인증 취소 공고", true},
		{"고용노동부", "명예산업안전감독관 운영규정 일부개정안 행정예고", true},
		{"고용노동부", "2027년 대·중소기업 안전보건 상생협력사업 설명회 개최 안내", true},
		{"고용노동부", "산업재해 예방 분야 조사·연구위원 최종 합격자 공고", false},
		{"고용노동부", "한국산업안전보건공단 임원(상임이사) 모집 공", false},
		{"고용노동부", "2026년도 제9차 훈련이수자평가 결과 공고", false},
		{"고용노동부", "2026년 우수공무원 추천 후보자 공개검증", false},
		{"안전보건공단", "「안전보건교육규칙」일부개정규칙(안) 예고", true},
		{"안전보건공단", "2026년도 하반기 작업환경측정 정도관리 실시 결과 알림", true},
		{"안전보건공단", "2026년도 5회차 신규 외국인력(E-9) 고용허가 신청 안내", false},
		{"안전보건공단 보도자료", "안전보건공단-인력공단, ‘외국인근로자 입국 전 VR체험교육 사업 협력‘", true},
		{"안전보건공단 보도자료", "“청렴의 시작, 안전의 완성!” 한국산업안전보건공단,  「감사인 및 준감사인 합동 워크숍」 개최", false},
		{"안전보건공단 보도자료", "한국산업안전보건공단 – KT, 안전문화 확산·안전격차 해소 위해 맞손", false},
		{"안전보건공단 보도자료", "[설명자료]  26. 10. 23.(금) 뉴시스,〔중상해·사망사고에도 95%는 '안전인증' 유지…취소는 12곳뿐〕 관련", false},
		{"새 갈래", "무엇이든", false},
	}
	for _, c := range cases {
		if got, why := Allow(c.cat, c.title); got != c.want {
			t.Errorf("Allow(%q, %q) = %v (%s), want %v", c.cat, c.title, got, why, c.want)
		}
	}
}

// SENDRULE_REPORT=1 go test -run Corpus -v ./internal/sendrule 로 모은 제목 전체가 어떻게 갈리는지 본다.
func TestCorpus(t *testing.T) {
	sent := 0
	for _, c := range corpus {
		ok, why := Allow(c.cat, c.title)
		if ok {
			sent++
		}
		if os.Getenv("SENDRULE_REPORT") == "1" {
			mark := "보류"
			if ok {
				mark = "보냄"
			}
			t.Logf("%s | %s | %s | %s", mark, c.cat, why, c.title)
		}
	}
	if sent == 0 || sent == len(corpus) {
		t.Fatalf("규칙이 전부 보내거나 전부 막는다(%d/%d)", sent, len(corpus))
	}
	t.Logf("보냄 %d / %d", sent, len(corpus))
}
