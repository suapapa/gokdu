package script

import "testing"

func TestParseTagsAndSentences(t *testing.T) {
	doc, err := Parse("안녕하세요. [smile:900] [nod] 오늘은 새 기능을 소개할게요.\n[surprised] [tilt] 잠깐, 이건 예상 밖인데요.")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Spoken == "" || len(doc.Sentences) < 2 {
		t.Fatalf("doc = %+v", doc)
	}
	foundSmile := false
	for _, s := range doc.Sentences {
		for _, tag := range s.Tags {
			if tag.Name == "smile" && tag.Arg == "900" {
				foundSmile = true
			}
		}
	}
	if !foundSmile {
		t.Fatalf("smile tag missing: %+v", doc.Sentences)
	}
	spoken, err := SpokenText("[nod] 안녕.")
	if err != nil {
		t.Fatal(err)
	}
	if spoken != "안녕." {
		t.Fatalf("spoken = %q", spoken)
	}
}

func TestParseRejectsUnknownTag(t *testing.T) {
	if _, err := Parse("안녕 [wave]"); err == nil {
		t.Fatal("expected unknown tag")
	}
}
