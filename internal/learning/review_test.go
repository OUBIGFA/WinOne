package learning

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewOrderRequeueAndWeakRound(t *testing.T) {
	v := Vocabulary{Saved: []VocabularyEntry{{Word: "known", Reviews: 3}, {Word: "later", Updated: 20}, {Word: "older", Updated: 10}, {Word: "one", Reviews: 1}, {Word: "two", Reviews: 2}, {Word: "next", Reviews: 2}}}
	var r Review
	r.Start(v, true, false, false)
	if r.Total != 5 || r.Cards[0].Word != "older" || r.Cards[1].Word != "later" {
		t.Fatal(r)
	}
	r.Grade(true)
	if len(r.Cards) != 5 {
		t.Fatal("cannot grade hidden answers")
	}
	r.Revealed = true
	r.Grade(false)
	if r.Cards[3].Word != "older" || r.Again != 1 || len(r.Weak) != 1 || r.Revealed {
		t.Fatal(r)
	}
	r.Skip()
	if r.Cards[4].Word != "later" {
		t.Fatal(r)
	}
	for len(r.Cards) > 0 {
		r.Revealed = true
		v.Remember(r.Cards[0].Word)
		r.Grade(true)
	}
	r.Start(v, true, true, true)
	if r.Total != 1 || r.Cards[0].Word != "older" || r.Cards[0].Reviews != 1 || len(r.Weak) > 0 {
		t.Fatal(r)
	}
	v.SetSaved(VocabularyEntry{Word: "OLDER"}, false)
	r.Refresh(v)
	if r.Total != 0 || len(r.Cards) != 0 {
		t.Fatal(r)
	}
	r.Start(v, false, true, false)
	if len(r.Cards) != 5 {
		t.Fatal("shuffle lost entries")
	}
}

func TestVocabularyPersistsAndExports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "words.json")
	v, err := LoadVocabulary(path)
	if err != nil || !v.AutoSpeak {
		t.Fatal(v, err)
	}
	e := VocabularyEntry{Word: " Quote ", Phonetic: "kwəʊt", Meaning: "say \"hello\"\n引用 | 摘录", Tags: []string{"my words"}, Lang: "en"}
	v.SetSaved(e, true)
	v.SetSaved(e, true)
	v.Remember("quote")
	for i := range 205 {
		v.Record(VocabularyEntry{Word: fmt.Sprint(i), Meaning: "例子"})
	}
	v.Record(VocabularyEntry{Word: "42", Meaning: "新释义"})
	v.AutoSpeak = false
	if err := v.Save(path); err != nil {
		t.Fatal(err)
	}
	v, err = LoadVocabulary(path)
	if err != nil || len(v.Saved) != 1 || v.Saved[0].Reviews != 1 || v.AutoSpeak || len(v.History) != 200 || v.History[0].Meaning != "新释义" || v.History[199].Word != "5" {
		t.Fatal("book did not survive re-open", err)
	}
	if got := v.Export("tsv"); got != "Quote\tkwəʊt<br>say \"hello\"<br>引用 | 摘录\tmy_words" {
		t.Fatal(got)
	}
	if got := v.Export("csv"); !strings.HasPrefix(got, "\uFEFFWord,Phonetic,Meaning,Lang,Reviews,Tags\n") || !strings.Contains(got, "\"\"hello\"\"") {
		t.Fatal(got)
	}
	if got := v.Export("md"); !strings.Contains(got, "<br>引用 \\| 摘录 | 1 |") {
		t.Fatal(got)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadVocabulary(path); err == nil {
		t.Fatal("invalid data accepted")
	}
}
