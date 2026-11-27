package dedupe

import "testing"

func TestParseDuplicateBySize(t *testing.T) {
	data := []byte(`{"28903":[[{"path":"C:\\media\\a.mp4","size":28903},{"path":"C:\\media\\b.mp4","size":28903}]]}`)
	groups, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || len(groups[0].Entries) != 2 {
		t.Fatalf("完全重复 JSON 解析失败: %+v", groups)
	}
}

func TestSensitivityFor(t *testing.T) {
	if p := sensitivityFor(""); p.imageDifference != "5" || p.subclipMatch != "0.5" {
		t.Fatalf("默认应为 standard: %+v", p)
	}
	if p := sensitivityFor("strict"); p.imageDifference != "2" || p.subclipMatch != "0.7" {
		t.Fatalf("strict 参数不对: %+v", p)
	}
	if p := sensitivityFor("loose"); p.imageDifference != "10" || p.subclipMatch != "0.35" {
		t.Fatalf("loose 参数不对: %+v", p)
	}
}

func TestParse(t *testing.T) {
	data := []byte(`[
		[
			{"path":"C:\\media\\a.mp4","size":10,"width":1920,"height":1080,"duration":12.5,"bitrate":3000000},
			{"path":"C:\\media\\b.mp4","size":12,"width":1280,"height":720,"duration":12.4,"bitrate":2000000}
		],
		[
			{"path":"C:\\media\\c.mp4","size":10,"error":"broken"}
		],
		[]
	]`)
	groups, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || len(groups[0].Entries) != 2 {
		t.Fatalf("解析结果不对: %+v", groups)
	}
	if groups[0].Entries[0].Width == nil || *groups[0].Entries[0].Width != 1920 {
		t.Fatalf("宽高未解析: %+v", groups[0].Entries[0])
	}
}
