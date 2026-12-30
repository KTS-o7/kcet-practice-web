package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// allSections is the section id stored on a full-paper attempt. No exam or section may use it.
const allSections = "all"

// Section is one part of an exam, such as a subject.
type Section struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	ShortName   string       `json:"short_name"`
	Color       string       `json:"color"`
	Paper       *PaperSpec   `json:"paper,omitempty"`
	Selection   string       `json:"selection,omitempty"`
	Scoring     *Scoring     `json:"scoring,omitempty"`
	Subsections []Subsection `json:"subsections,omitempty"`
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

type Resource struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Profile is an exam's exam.json: everything about the exam that is not a question.
type Profile struct {
	PracticeNote        string         `json:"practice_note,omitempty"`
	PaperLabel          string         `json:"paper_label,omitempty"`
	PaperByVersion      bool           `json:"paper_by_version,omitempty"`
	Resources           []Resource     `json:"resources,omitempty"`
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
	Scoring             Scoring        `json:"scoring"`
	Selection           string         `json:"selection"`
	Timing              string         `json:"timing"`
}

// Exam is one exam folder: its profile and everything loaded from the folder.
type Exam struct {
	Profile   Profile
	Questions map[string]*Question   // every question of this exam
	BySection map[string][]*Question // verified questions only
	Chapters  map[string][]Chapter   // by section
	Papers    []Paper
	Flagged   int
	metadata  []byte // immutable, shared across authenticated requests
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
	e.metadata = e.buildMetadata()
	return e, nil
}

var (
	examIDRE    = regexp.MustCompile(`^[a-z0-9-]+$`)
	contentIDRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)
	imageRE     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
	// sectionColors are the palette names the frontend can render.
	sectionColors = map[string]bool{"amber": true, "teal": true, "purple": true, "blue": true, "rose": true, "green": true}
)

func (l *examLoader) readProfile(dir string, e *Exam) error {
	file := dir + "/exam.json"
	b, err := fs.ReadFile(l.fsys, file)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	e.Profile = Profile{
		Scoring: defaultScoring, Selection: "single", Timing: "shared",
		Labels:        Labels{Section: "Section", SectionPlural: "Sections", Chapter: "Chapter", ChapterPlural: "Chapters", AnswerKeyKind: "official"},
		ChapterGroups: []ChapterGroup{},
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e.Profile); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if len(bytes.TrimSpace(b[dec.InputOffset():])) > 0 {
		return fmt.Errorf("%s: unexpected data after profile", file)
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
	case strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.FullLabel) == "" || strings.TrimSpace(p.PastPaperSourceType) == "":
		return errors.New("name, full_label and past_paper_source_type must not be blank")
	case !validSelection(p.Selection) || p.Selection == "":
		return fmt.Errorf("unknown selection %q", p.Selection)
	case p.Timing != "shared" && p.Timing != "section":
		return fmt.Errorf("unknown timing %q", p.Timing)
	}
	for _, label := range []string{p.Labels.Section, p.Labels.SectionPlural, p.Labels.Chapter, p.Labels.ChapterPlural, p.Labels.AnswerKeyKind} {
		if strings.TrimSpace(label) == "" {
			return errors.New("labels must not be blank")
		}
	}
	for _, r := range p.Resources {
		u, err := url.Parse(r.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.TrimSpace(r.Label) == "" {
			return errors.New("resources need a label and an HTTPS URL without credentials")
		}
	}
	groups := map[string]bool{}
	for _, group := range p.ChapterGroups {
		if strings.TrimSpace(group.Key) == "" || strings.TrimSpace(group.Label) == "" || groups[group.Key] {
			return fmt.Errorf("invalid or duplicate chapter group %q", group.Key)
		}
		groups[group.Key] = true
	}
	if len(p.Sections) == 0 {
		return errors.New("no sections")
	}
	seen := map[string]bool{}
	for _, s := range p.Sections {
		switch {
		case !contentIDRE.MatchString(s.ID):
			return fmt.Errorf("invalid section id %q", s.ID)
		case strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.ShortName) == "":
			return fmt.Errorf("section %s requires name and short_name", s.ID)
		case !validSelection(s.Selection):
			return fmt.Errorf("section %s: unknown selection %q", s.ID, s.Selection)
		case s.ID == allSections:
			return fmt.Errorf("section id %q is reserved", s.ID)
		case seen[s.ID]:
			return fmt.Errorf("section id %q is used twice", s.ID)
		case !sectionColors[s.Color]:
			return fmt.Errorf("section %s: unknown color %q", s.ID, s.Color)
		}
		seen[s.ID] = true
		paper := s.paper(p.Paper)
		if paper.Questions <= 0 || paper.DurationS <= 0 {
			return fmt.Errorf("section %s requires positive paper.questions and paper.duration_s", s.ID)
		}
		total := 0
		subIDs := map[string]bool{}
		for _, sub := range s.Subsections {
			if !contentIDRE.MatchString(sub.ID) || subIDs[sub.ID] || strings.TrimSpace(sub.Name) == "" || !validSelection(sub.Selection) || sub.Questions <= 0 {
				return fmt.Errorf("section %s: invalid or duplicate subsection %q", s.ID, sub.ID)
			}
			if sub.AnswerLimit != nil && (*sub.AnswerLimit <= 0 || *sub.AnswerLimit > sub.Questions) {
				return fmt.Errorf("section %s, subsection %s: answer_limit must be between 1 and questions", s.ID, sub.ID)
			}
			subIDs[sub.ID] = true
			total += sub.Questions
		}
		if len(s.Subsections) > 0 && total != paper.Questions {
			return fmt.Errorf("section %s: subsection counts must sum to %d questions", s.ID, paper.Questions)
		}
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
	for i, n := range p.Quick.Counts {
		if i > 0 && n <= p.Quick.Counts[i-1] {
			return errors.New("quick.counts must be in strictly increasing order")
		}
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
	for id, chapters := range e.Chapters {
		if _, ok := e.Section(id); !ok {
			return fmt.Errorf("%s/chapters.json: unknown section %q", dir, id)
		}
		seen := map[string]bool{}
		for _, ch := range chapters {
			if !contentIDRE.MatchString(ch.ID) || seen[ch.ID] || strings.TrimSpace(ch.Name) == "" {
				return fmt.Errorf("%s/chapters.json: invalid or duplicate chapter %q in %s", dir, ch.ID, id)
			}
			seen[ch.ID] = true
		}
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
			if q == nil || !contentIDRE.MatchString(q.ID) {
				return fmt.Errorf("%s: missing or invalid question id", p)
			}
			if first, dup := l.origin[q.ID]; dup {
				return fmt.Errorf("%s: duplicate question id %s, first defined in %s", p, q.ID, first)
			}
			if !sections[q.Subject] {
				return fmt.Errorf("%s: question %s has subject %q, which is not a section of this exam", p, q.ID, q.Subject)
			}
			if folder != q.Subject {
				return fmt.Errorf("%s: question %s has subject %q but sits in questions/%s", p, q.ID, q.Subject, folder)
			}
			l.origin[q.ID] = p
			if q.Status == "verified" {
				if err := l.checkQuestion(e, q); err != nil {
					return fmt.Errorf("%s: question %s: %w", p, q.ID, err)
				}
				e.BySection[q.Subject] = append(e.BySection[q.Subject], q)
			}
			if len(q.Accepted) == 0 && q.Answer != nil {
				q.Accepted = []int{*q.Answer}
			}
			e.Questions[q.ID] = q
			l.exams.Questions[q.ID] = q
			if q.Status == "flagged" {
				e.Flagged++
			}
		}
		return nil
	})
}

func (l *examLoader) checkQuestion(e *Exam, q *Question) error {
	if q.Chapter != "" && !contentIDRE.MatchString(q.Chapter) {
		return fmt.Errorf("invalid chapter %q", q.Chapter)
	}
	if strings.TrimSpace(q.Stem) == "" {
		return errors.New("a stem is required")
	}
	if err := e.resolveRule(q); err != nil {
		return err
	}
	if q.rule.Selection == "typed" {
		if err := q.checkTyped(); err != nil {
			return err
		}
	} else if err := q.checkOptions(); err != nil {
		return err
	}
	for _, name := range q.Images {
		if !imageRE.MatchString(name) {
			return fmt.Errorf("invalid image name %q", name)
		}
		info, err := fs.Stat(l.fsys, path.Join(e.Profile.ID, "images", name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("missing or empty image %q", name)
		}
	}
	return nil
}

// checkTyped checks a typed question and stores its key in the form answers are compared in.
func (q *Question) checkTyped() error {
	if len(q.Options) > 0 || q.Answer != nil || len(q.Accepted) > 0 {
		return errors.New("a typed question takes accepted_text, not options, answer or accepted")
	}
	if len(q.AcceptedText) == 0 {
		return errors.New("a typed question requires accepted_text")
	}
	for i, key := range q.AcceptedText {
		n, ok := typedNumber(key)
		if !ok || slices.Contains(q.AcceptedText[:i], n) {
			return fmt.Errorf("invalid or duplicate accepted_text %q", key)
		}
		q.AcceptedText[i] = n
	}
	q.Options = []string{} // the client reads a list, never null
	return nil
}

func (q *Question) checkOptions() error {
	if len(q.AcceptedText) > 0 {
		return errors.New("accepted_text is for typed questions only")
	}
	if len(q.Options) < 2 || len(q.Options) > 26 {
		return errors.New("2 to 26 options are required")
	}
	for _, option := range q.Options {
		if strings.TrimSpace(option) == "" {
			return errors.New("empty option")
		}
	}
	seen := map[int]bool{}
	for _, key := range q.Accepted {
		if key < 0 || key >= len(q.Options) || seen[key] {
			return fmt.Errorf("invalid or duplicate accepted option %d", key)
		}
		seen[key] = true
	}
	if q.Answer == nil && q.rule.Selection == "multiple" {
		q.Answer = &q.Accepted[0]
	}
	if q.Answer == nil || *q.Answer < 0 || *q.Answer >= len(q.Options) || (len(seen) > 0 && !seen[*q.Answer]) {
		return errors.New("answer must be a valid accepted option")
	}
	return nil
}

// slug turns a version ("Slot 1") into something that can sit in a paper id.
func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// paperName is the title of a year paper: the exam name, the year, the version (a slot, when
// the exam keeps one paper per version) and the exam's own label for it, e.g. "KCET 2024" or
// "CAT 2025 Slot 1 (MCQs only)".
func (e *Exam) paperName(year int, version string) string {
	name := fmt.Sprintf("%s %d", e.Profile.Name, year)
	if e.Profile.PaperByVersion && version != "" {
		name += " " + version
	}
	if label := strings.TrimSpace(e.Profile.PaperLabel); label != "" {
		name += " " + label
	}
	return name
}

// paperVersion is the version a paper's questions belong to. Exams that keep one paper per
// slot (paper_by_version) split on it; every other exam keeps one paper per year and section.
func (e *Exam) paperVersion(q *Question) string {
	if !e.Profile.PaperByVersion {
		return ""
	}
	return q.Source.Version
}

// buildPapers groups the live past-paper questions into one paper per year and section, or
// per year, version and section when the exam keeps one paper per version.
func (e *Exam) buildPapers() {
	papers := map[string]*Paper{}
	for _, s := range e.Profile.Sections {
		for _, q := range e.BySection[s.ID] {
			if q.Source.Type != e.Profile.PastPaperSourceType || q.Source.Year <= 0 {
				continue
			}
			version := e.paperVersion(q)
			id := fmt.Sprintf("%s-%d-%s", e.Profile.ID, q.Source.Year, s.ID)
			if version != "" {
				id = fmt.Sprintf("%s-%d-%s-%s", e.Profile.ID, q.Source.Year, slug(version), s.ID)
			}
			pp := papers[id]
			if pp == nil {
				pp = &Paper{ID: id, Subject: s.ID, Year: q.Source.Year, Name: e.paperName(q.Source.Year, version)}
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
func (e *Exam) Public(q *Question, rule QuestionRule) PublicQuestion {
	label := q.Source.Name
	if q.Source.Number > 0 {
		label = fmt.Sprintf("%s · Q%d", label, q.Source.Number)
	}
	imgs := make([]string, 0, len(q.Images))
	for _, name := range q.Images {
		imgs = append(imgs, "/img/"+e.Profile.ID+"/"+name)
	}
	return PublicQuestion{rule, q.ID, q.Chapter, e.ChapterLabel(q.Subject, q.Chapter), q.Stem, q.Options, imgs, label}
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
