package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path"
	"regexp"
	"sort"
	"strings"
)

// allSections is the section id stored on a full-paper attempt. No exam or section may use it.
const allSections = "all"

// Section is one part of an exam, such as a subject.
type Section struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	Color     string `json:"color"`
}

// PaperSpec is one section's paper in the real exam.
type PaperSpec struct {
	Questions int `json:"questions"`
	DurationS int `json:"duration_s"`
}

// QuickSpec times a short test drawn from a section.
type QuickSpec struct {
	SecondsPerQuestion int   `json:"seconds_per_question"`
	Counts             []int `json:"counts"`
	DefaultCount       int   `json:"default_count"`
	MaxCount           int   `json:"max_count"`
}

// ChapterGroup is a heading in the chapter picker, matched against a chapter's class.
type ChapterGroup struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Features says which optional parts of the app an exam uses.
type Features struct {
	OutOfSyllabus bool `json:"out_of_syllabus"`
}

// Labels are the words the app uses for an exam's parts.
type Labels struct {
	Section       string `json:"section"`
	SectionPlural string `json:"section_plural"`
	Chapter       string `json:"chapter"`
	ChapterPlural string `json:"chapter_plural"`
	AnswerKeyKind string `json:"answer_key_kind"`
	PaperNote     string `json:"paper_note"`
}

// Profile is an exam's exam.json: everything about the exam that is not a question.
type Profile struct {
	ID                  string         `json:"id"`
	Name                string         `json:"name"`
	FullLabel           string         `json:"full_label"`
	Sections            []Section      `json:"sections"`
	Paper               PaperSpec      `json:"paper"`
	Quick               QuickSpec      `json:"quick"`
	PastPaperSourceType string         `json:"past_paper_source_type"`
	ChapterGroups       []ChapterGroup `json:"chapter_groups"`
	Features            Features       `json:"features"`
	Labels              Labels         `json:"labels"`
}

// Exam is one exam folder: its profile and everything loaded from the folder.
type Exam struct {
	Profile   Profile
	Questions map[string]*Question   // every question of this exam
	BySection map[string][]*Question // verified, four options
	Chapters  map[string][]Chapter   // by section
	Papers    []Paper
	Flagged   int
}

// Exams is every exam in the corpus.
type Exams struct {
	List      []*Exam // lexical order of id
	ByID      map[string]*Exam
	Questions map[string]*Question // every question of every exam, keyed by id
}

// LoadExams reads every exam folder at the root of fsys, in lexical order of folder name. Each
// folder needs an exam.json profile and a questions/<section>/ folder per section. A profile or
// question that breaks a rule is an error: a half-added exam must stop the app, not load quietly.
func LoadExams(fsys fs.FS) (*Exams, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	l := &examLoader{
		fsys:   fsys,
		exams:  &Exams{ByID: map[string]*Exam{}, Questions: map[string]*Question{}},
		origin: map[string]string{},
	}
	for _, ent := range entries { // fs.ReadDir sorts by name, which is the order of List
		if !ent.IsDir() {
			continue // files directly under the root are ignored
		}
		e, err := l.exam(ent.Name())
		if err != nil {
			return nil, err
		}
		l.exams.List = append(l.exams.List, e)
		l.exams.ByID[e.Profile.ID] = e
	}
	if len(l.exams.List) == 0 {
		return nil, errors.New("no exam folder with an exam.json")
	}
	return l.exams, nil
}

// examLoader reads one exam folder at a time into the Exams being built.
type examLoader struct {
	fsys   fs.FS
	exams  *Exams
	origin map[string]string // question id -> the file that defined it
}

func (l *examLoader) exam(dir string) (*Exam, error) {
	e := &Exam{
		Questions: map[string]*Question{},
		BySection: map[string][]*Question{},
		Chapters:  map[string][]Chapter{},
	}
	if err := l.readProfile(dir, e); err != nil {
		return nil, err
	}
	if err := l.checkSections(dir, e.Profile); err != nil {
		return nil, err
	}
	if err := l.readChapters(dir, e); err != nil {
		return nil, err
	}
	if err := l.readQuestions(dir, e); err != nil {
		return nil, err
	}
	e.buildPapers()
	return e, nil
}

var (
	examIDRE = regexp.MustCompile(`^[a-z0-9-]+$`)
	// sectionColors are the palette names the frontend can render.
	sectionColors = map[string]bool{"amber": true, "teal": true, "purple": true, "blue": true, "rose": true, "green": true}
)

func (l *examLoader) readProfile(dir string, e *Exam) error {
	file := dir + "/exam.json"
	b, err := fs.ReadFile(l.fsys, file)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if err := json.Unmarshal(b, &e.Profile); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if err := checkProfile(dir, e.Profile); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

func checkProfile(dir string, p Profile) error {
	switch {
	case p.ID != dir:
		return fmt.Errorf("id %q is not the folder name %q", p.ID, dir)
	case !examIDRE.MatchString(p.ID):
		return fmt.Errorf("id %q must be lower-case letters, digits and dashes", p.ID)
	case p.ID == allSections:
		return fmt.Errorf("id %q is reserved", p.ID)
	}
	if len(p.Sections) == 0 {
		return errors.New("no sections")
	}
	seen := map[string]bool{}
	for _, s := range p.Sections {
		switch {
		case s.ID == "":
			return errors.New("a section has no id")
		case s.ID == allSections:
			return fmt.Errorf("section id %q is reserved", s.ID)
		case seen[s.ID]:
			return fmt.Errorf("section id %q is used twice", s.ID)
		case !sectionColors[s.Color]:
			return fmt.Errorf("section %s: unknown color %q", s.ID, s.Color)
		}
		seen[s.ID] = true
	}
	for _, n := range []struct {
		name  string
		value int
	}{
		{"paper.questions", p.Paper.Questions},
		{"paper.duration_s", p.Paper.DurationS},
		{"quick.seconds_per_question", p.Quick.SecondsPerQuestion},
		{"quick.max_count", p.Quick.MaxCount},
	} {
		if n.value <= 0 {
			return fmt.Errorf("%s must be positive, got %d", n.name, n.value)
		}
	}
	if n := p.Quick.DefaultCount; n < 1 || n > p.Quick.MaxCount {
		return fmt.Errorf("quick.default_count must be between 1 and quick.max_count (%d), got %d", p.Quick.MaxCount, n)
	}
	if len(p.Quick.Counts) == 0 {
		return errors.New("quick.counts must not be empty")
	}
	for _, n := range p.Quick.Counts {
		if n < 1 || n > p.Quick.MaxCount {
			return fmt.Errorf("quick.counts must be between 1 and quick.max_count (%d), got %d", p.Quick.MaxCount, n)
		}
	}
	return nil
}

// checkSections makes the folders and the profile agree: every section has a questions folder,
// and every questions folder is a section.
func (l *examLoader) checkSections(dir string, p Profile) error {
	entries, err := fs.ReadDir(l.fsys, dir+"/questions")
	if err != nil {
		return fmt.Errorf("%s/questions: %w", dir, err)
	}
	listed := map[string]bool{}
	for _, s := range p.Sections {
		listed[s.ID] = true
	}
	have := map[string]bool{}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		if !listed[ent.Name()] {
			return fmt.Errorf("%s/questions/%s is not a section of the profile", dir, ent.Name())
		}
		have[ent.Name()] = true
	}
	for _, s := range p.Sections {
		if !have[s.ID] {
			return fmt.Errorf("section %s has no %s/questions/%s folder", s.ID, dir, s.ID)
		}
	}
	return nil
}

// readChapters reads the optional chapters.json: chapter names per section.
func (l *examLoader) readChapters(dir string, e *Exam) error {
	b, err := fs.ReadFile(l.fsys, dir+"/chapters.json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &e.Chapters); err != nil {
		return fmt.Errorf("%s/chapters.json: %w", dir, err)
	}
	return nil
}

func (l *examLoader) readQuestions(dir string, e *Exam) error {
	sections := map[string]bool{}
	for _, s := range e.Profile.Sections {
		sections[s.ID] = true
	}
	return fs.WalkDir(l.fsys, dir+"/questions", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".json" {
			return err
		}
		b, err := fs.ReadFile(l.fsys, p)
		if err != nil {
			return err
		}
		var qs []*Question
		if err := json.Unmarshal(b, &qs); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		folder, _, nested := strings.Cut(strings.TrimPrefix(p, dir+"/questions/"), "/")
		if !nested {
			folder = "" // a file directly under questions/, in no section folder
		}
		for _, q := range qs {
			if q == nil || q.ID == "" {
				return fmt.Errorf("%s: missing question id", p)
			}
			if first, dup := l.origin[q.ID]; dup {
				return fmt.Errorf("%s: duplicate question id %s, first defined in %s", p, q.ID, first)
			}
			if !sections[q.Subject] {
				return fmt.Errorf("%s: question %s has subject %q, which is not a section of this exam", p, q.ID, q.Subject)
			}
			if folder != "" && folder != q.Subject {
				log.Printf("%s: question %s has subject %q but sits in questions/%s", p, q.ID, q.Subject, folder)
			}
			l.origin[q.ID] = p
			if len(q.Accepted) == 0 {
				q.Accepted = []int{q.Answer}
			}
			e.Questions[q.ID] = q
			l.exams.Questions[q.ID] = q
			if q.Status == "flagged" {
				e.Flagged++
			}
			if q.Status == "verified" && len(q.Options) == 4 {
				e.BySection[q.Subject] = append(e.BySection[q.Subject], q)
			}
		}
		return nil
	})
}

// buildPapers groups the live past-paper questions into one paper per year and section.
func (e *Exam) buildPapers() {
	papers := map[string]*Paper{}
	for _, s := range e.Profile.Sections {
		for _, q := range e.BySection[s.ID] {
			if q.Source.Type != e.Profile.PastPaperSourceType || q.Source.Year <= 0 {
				continue
			}
			id := fmt.Sprintf("%s-%d-%s", e.Profile.ID, q.Source.Year, s.ID)
			pp := papers[id]
			if pp == nil {
				pp = &Paper{ID: id, Subject: s.ID, Year: q.Source.Year, Name: fmt.Sprintf("%s %d", e.Profile.Name, q.Source.Year)}
				papers[id] = pp
			}
			pp.QuestionIDs = append(pp.QuestionIDs, q.ID)
		}
	}
	for _, p := range papers {
		sort.Slice(p.QuestionIDs, func(i, j int) bool {
			return e.Questions[p.QuestionIDs[i]].Source.Number < e.Questions[p.QuestionIDs[j]].Source.Number
		})
		p.Count = len(p.QuestionIDs)
		e.Papers = append(e.Papers, *p)
	}
	sort.Slice(e.Papers, func(i, j int) bool {
		if e.Papers[i].Year != e.Papers[j].Year {
			return e.Papers[i].Year > e.Papers[j].Year
		}
		return e.Papers[i].Subject < e.Papers[j].Subject
	})
}

// Section looks a section up by id.
func (e *Exam) Section(id string) (Section, bool) {
	for _, s := range e.Profile.Sections {
		if s.ID == id {
			return s, true
		}
	}
	return Section{}, false
}

// ChapterLabel is a chapter's name in the given section. Chapter names belong to a section, so
// the same id in two sections can have two names.
func (e *Exam) ChapterLabel(section, chapter string) string {
	for _, ch := range e.Chapters[section] {
		if ch.ID == chapter {
			return ch.Name
		}
	}
	if chapter == "" {
		return "Uncategorised"
	}
	return strings.ReplaceAll(chapter, "-", " ")
}

// Public is what the client sees during a test: no answer.
func (e *Exam) Public(q *Question) PublicQuestion {
	label := q.Source.Name
	if q.Source.Number > 0 {
		label = fmt.Sprintf("%s · Q%d", label, q.Source.Number)
	}
	imgs := make([]string, 0, len(q.Images))
	for _, name := range q.Images {
		imgs = append(imgs, "/img/"+e.Profile.ID+"/"+name)
	}
	return PublicQuestion{q.ID, q.Subject, q.Chapter, e.ChapterLabel(q.Subject, q.Chapter), q.Stem, q.Options, imgs, label}
}

// ExamOf is the exam a question belongs to, nil when the id is unknown.
func (x *Exams) ExamOf(qid string) *Exam {
	for _, e := range x.List {
		if _, ok := e.Questions[qid]; ok {
			return e
		}
	}
	return nil
}
