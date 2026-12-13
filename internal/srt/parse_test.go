package srt

import "testing"

func TestParseReadsTimedDialogue(t *testing.T) {
	src := "\ufeff1\r\n00:00:01,000 --> 00:00:02,500\r\n안녕하세요.\r\n오늘은 소개할게요.\r\n\r\n2\r\n00:00:03.000 --> 00:00:04,20\r\n잠깐만요?\r\n"
	cues, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("cues = %+v", cues)
	}
	if cues[0].StartMS != 1000 || cues[0].EndMS != 2500 || cues[0].Text != "안녕하세요. 오늘은 소개할게요." {
		t.Fatalf("first = %+v", cues[0])
	}
	if cues[1].StartMS != 3000 || cues[1].EndMS != 4200 || cues[1].Text != "잠깐만요?" {
		t.Fatalf("second = %+v", cues[1])
	}
}

func TestParseRejectsBadTiming(t *testing.T) {
	if _, err := Parse(""); err == nil {
		t.Fatal("expected empty error")
	}
	if _, err := Parse("1\n00:00:02,000 --> 00:00:01,000\nhello\n"); err == nil {
		t.Fatal("expected reversed range error")
	}
	if _, err := Parse("1\n00:00:01,000 --> 00:00:02,000\n\n"); err == nil {
		t.Fatal("expected missing dialogue error")
	}
}
