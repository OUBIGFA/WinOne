package learning

// Adapted from HoverDict's core/vocab.rs and settings.rs (GPL-3.0).
// WinOne keeps one atomic snapshot for all translation windows.
import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"time"

	"winone/internal/settings"
)

type VocabularyEntry struct {
	Word, Phonetic, Meaning, Lang string
	Tags                          []string
	Reviews                       uint64
	Created, Updated              int64
}

type Vocabulary struct {
	Saved, History []VocabularyEntry
	AutoSpeak      bool
}

func LoadVocabulary(path string) (Vocabulary, error) {
	book := Vocabulary{AutoSpeak: true}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return book, nil
	}
	if err != nil {
		return book, err
	}
	if strings.TrimSpace(string(data)) == "null" {
		return book, errors.New("生词本内容无效")
	}
	err = json.Unmarshal(data, &book)
	return book, err
}

func (v Vocabulary) Save(path string) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return settings.WriteAtomic(path, data)
}

func (v Vocabulary) Index(word string) int {
	word = strings.TrimSpace(word)
	return slices.IndexFunc(v.Saved, func(e VocabularyEntry) bool { return strings.EqualFold(e.Word, word) })
}

func (v *Vocabulary) Record(e VocabularyEntry) {
	e.Word = strings.TrimSpace(e.Word)
	e.Meaning = strings.TrimSpace(e.Meaning)
	if e.Word == "" || e.Meaning == "" {
		return
	}
	if e.Lang == "" {
		e.Lang = "auto"
	}
	e.Updated = time.Now().Unix()
	i := slices.IndexFunc(v.History, func(a VocabularyEntry) bool { return a.Word == e.Word })
	if i >= 0 {
		v.History = slices.Delete(v.History, i, i+1)
	}
	v.History = slices.Insert(v.History, 0, e)
	if len(v.History) > 200 {
		v.History = slices.Delete(v.History, 200, len(v.History))
	}
}

func (v *Vocabulary) SetSaved(e VocabularyEntry, save bool) {
	e.Word = strings.TrimSpace(e.Word)
	e.Meaning = strings.TrimSpace(e.Meaning)
	i := v.Index(e.Word)
	if !save && i >= 0 {
		v.Saved = slices.Delete(v.Saved, i, i+1)
	}
	if !save || i >= 0 || e.Word == "" || e.Meaning == "" {
		return
	}
	if e.Lang == "" {
		e.Lang = "auto"
	}
	e.Created = time.Now().Unix()
	e.Updated = e.Created
	e.Reviews = 0
	v.Saved = slices.Insert(v.Saved, 0, e)
}

func (v *Vocabulary) Remember(word string) {
	if i := v.Index(word); i >= 0 {
		if v.Saved[i].Reviews < ^uint64(0) {
			v.Saved[i].Reviews++
		}
		v.Saved[i].Updated = time.Now().Unix()
	}
}

type Review struct {
	Cards        []VocabularyEntry
	Weak         map[string]bool
	Total, Again int
	Revealed     bool
}

// Start uses either the current filter or just the previous round's misses.
func (r *Review) Start(v Vocabulary, unmastered, shuffle, weakOnly bool) {
	var cards []VocabularyEntry
	for _, e := range v.Saved {
		if weakOnly && !r.Weak[e.Word] || !weakOnly && unmastered && e.Reviews >= 3 {
			continue
		}
		cards = append(cards, e)
	}
	if shuffle {
		rand.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	} else {
		slices.SortStableFunc(cards, func(a, b VocabularyEntry) int {
			return cmp.Or(cmp.Compare(a.Reviews, b.Reviews), cmp.Compare(a.Updated, b.Updated))
		})
	}
	*r = Review{Cards: cards, Total: len(cards), Weak: make(map[string]bool)}
}

// Refresh existing cards without adding new words to a round in progress.
func (r *Review) Refresh(v Vocabulary) {
	if r.Total == 0 {
		return
	}
	byWord := make(map[string]VocabularyEntry, len(v.Saved))
	for _, e := range v.Saved {
		byWord[e.Word] = e
	}
	cards := r.Cards[:0]
	for i, old := range r.Cards {
		if e, ok := byWord[old.Word]; ok {
			cards = append(cards, e)
		} else {
			r.Total--
			if i == 0 {
				r.Revealed = false
			}
		}
	}
	r.Cards = cards
	for word := range r.Weak {
		if _, ok := byWord[word]; !ok {
			delete(r.Weak, word)
		}
	}
}

func (r *Review) Skip() {
	if len(r.Cards) < 2 {
		return
	}
	r.Cards = append(r.Cards[1:], r.Cards[0])
	r.Revealed = false
}

func (r *Review) Grade(known bool) {
	if len(r.Cards) == 0 || !r.Revealed {
		return
	}
	e := r.Cards[0]
	r.Cards = r.Cards[1:]
	if !known {
		r.Weak[e.Word] = true
		r.Again++
		r.Cards = slices.Insert(r.Cards, min(3, len(r.Cards)), e)
	}
	r.Revealed = false
}

func (v Vocabulary) Export(format string) string {
	if len(v.Saved) == 0 {
		return ""
	}
	var lines []string
	switch format {
	case "csv":
		lines = append(lines, "\uFEFFWord,Phonetic,Meaning,Lang,Reviews,Tags")
	case "md":
		lines = append(lines, "| Word | Phonetic | Meaning | Reviews |", "| :--- | :--- | :--- | :---: |")
	case "tsv":
	default:
		return ""
	}
	csv := func(s string) string { return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\"" }
	tsv := strings.NewReplacer("\t", " ", "\r\n", "<br>", "\n", "<br>", "\r", "<br>")
	md := strings.NewReplacer("|", "\\|", "\r\n", "<br>", "\n", "<br>", "\r", "<br>")
	for _, e := range v.Saved {
		switch format {
		case "csv":
			lines = append(lines, fmt.Sprintf("%s,%s,%s,%s,%d,%s", csv(e.Word), csv(e.Phonetic), csv(e.Meaning), csv(e.Lang), e.Reviews, csv(strings.Join(e.Tags, ";"))))
		case "tsv":
			back := tsv.Replace(e.Meaning)
			if e.Phonetic != "" {
				back = tsv.Replace(e.Phonetic) + "<br>" + back
			}
			var tags []string
			for _, tag := range e.Tags {
				tags = append(tags, strings.Join(strings.Fields(tag), "_"))
			}
			if len(tags) == 0 {
				tags = []string{"WinOne"}
			}
			lines = append(lines, tsv.Replace(e.Word)+"\t"+back+"\t"+strings.Join(tags, " "))
		case "md":
			lines = append(lines, fmt.Sprintf("| %s | %s | %s | %d |", md.Replace(e.Word), md.Replace(e.Phonetic), md.Replace(e.Meaning), e.Reviews))
		}
	}
	return strings.Join(lines, "\n")
}
