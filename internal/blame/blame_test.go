package blame

import "testing"

func TestParsePorcelainAndDomainMatcher(t *testing.T) {
	sha1 := "1111111111111111111111111111111111111111"
	sha2 := "2222222222222222222222222222222222222222"
	raw := sha1 + " 1 1 2\n" +
		"author Alice\n" +
		"author-mail <alice@corp.com>\n" +
		"boundary\n" +
		"filename a.c\n" +
		"\tint a = 1;\n" +
		sha1 + " 2 2\n" +
		"\tint b = 2;\n" +
		sha2 + " 3 3 1\n" +
		"author Bob\n" +
		"author-mail <bob@sub.corp.com>\n" +
		"filename a.c\n" +
		"\tint c = 3;\n"

	attrs, err := ParsePorcelain([]byte(raw))
	if err != nil {
		t.Fatalf("ParsePorcelain: %v", err)
	}
	if len(attrs) != 3 {
		t.Fatalf("got %d attrs, want 3", len(attrs))
	}
	if attrs[0].Commit != sha1 || attrs[0].Email != "alice@corp.com" || !attrs[0].Boundary {
		t.Errorf("attrs[0] = %+v", attrs[0])
	}
	if attrs[1].Commit != sha1 || attrs[1].Email != "alice@corp.com" || !attrs[1].Boundary {
		t.Errorf("attrs[1] (grouped) = %+v", attrs[1])
	}
	if attrs[2].Commit != sha2 || attrs[2].Email != "bob@sub.corp.com" || attrs[2].Boundary {
		t.Errorf("attrs[2] = %+v", attrs[2])
	}

	mExact := NewEmailMatcher([]string{"alice@corp.com", "@corp.com.cn"})
	if !mExact.MatchEmail("alice@corp.com") {
		t.Error("expected alice@corp.com to match")
	}
	if mExact.MatchEmail("bob@corp.com") {
		t.Error("expected bob@corp.com not to match exact alice@corp.com")
	}
	if !mExact.MatchEmail("carol@corp.com.cn") {
		t.Error("expected carol@corp.com.cn to match @corp.com.cn shorthand")
	}

	mSub := NewEmailMatcher([]string{"*@corp.com", "*@*.corp.com"})
	if !mSub.MatchEmail("bob@sub.corp.com") {
		t.Error("expected bob@sub.corp.com to match *@*.corp.com")
	}
	if mSub.MatchEmail("bob@notcorp.com") {
		t.Error("expected bob@notcorp.com not to match")
	}
}
