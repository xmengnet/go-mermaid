// Package gantt 解析并绘制 Mermaid gantt 图表。
//
// 解析器遵循 mermaid@12.4.1 的 `gantt.jison` 语法与 `ganttDb.js` 的
// 任务编译逻辑：
//
//	gantt
//	  title       <text>
//	  dateFormat  YYYY-MM-DD
//	  axisFormat  %Y-%m-%d
//	  tickInterval 1week
//	  excludes    weekends
//	  includes    2014-01-08
//	  todayMarker off
//	  weekday     monday
//	  weekend     saturday
//	  topAxis
//	  displayMode compact
//	  section <name>
//	  Task text :[tags,] [id,] <start>, <end|duration>
//
// 任务数据完全按照 `parseData`/`compileData` 解码：先剥离前导标签
// （active、done、crit、milestone、vert），再读取一个、两个或三个
// 逗号分隔字段（仅 end、start+end、id+start+end）。
// start 接受格式化日期、时长（相对于前一个任务）、
// `after <ids>`（最晚的 end）；end 还接受 `until <ids>`。
// 时长写作 `5d`、`24h`、`2w`、`3M`、`1y`、`30m`、`10s`、`250ms`。
//
// 渲染器移植了 `ganttRenderer.js`，呈现 mermaid 的经典外观：section
// 色带与标题、带 3px 圆角的条纹任务条（milestone 是
// 菱形）、由 d3 生成刻度的垂直时间网格、today line
// 以及标题。Mermaid 沿底边绘制时间轴，并额外
// 在设置 `topAxis` 时在顶部再画一条；桌面客户端默认同时绘制两条，
// 因为顶部时间轴正是读者对 gantt 图表的预期，而
// `topAxis false` 会关闭顶部那条。颜色取自 mermaid 的默认
// 与深色主题。
//
// `displayMode compact` 会把同一 section 中不重叠的任务打包到共享
// 行上（ganttRenderer.getMaxIntersections）；不设置时每个任务独占一行。
//
// 已知差距（明确记录而非静默丢弃）：
//   - `click ... href/call` 语句会解析进 Diagram.Links，并把条形标记为
//     `clickable` class，但 SVG 仍然是惰性的：没有任何地方
//     用 <a> 元素包裹任务。
//   - 若某个任务的 start 无法解析（`after` 引用成环或指向未知任务），
//     会报解析错误，而不是不带上日期地绘制出来
//     （mermaid 在十轮编译之后正是如此）。
//   - 小数形式的 `M`/`y` 时长会被截断为整月/整年，
//     与 dayjs 一致。
package gantt

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultWidth 是未设置 Diagram.Width 时的图表宽度。Mermaid 使用
// 容器元素的宽度，而库没有容器元素。
const DefaultWidth = 1000.0

// Task 是一条编译后的 Gantt 条形。
type Task struct {
	ID      string
	Text    string
	Section string

	Start time.Time
	End   time.Time
	// RenderEnd 是 `excludes` 把结束时间向右推后，条形实际按之绘制的
	// 结束时间；没有任何一天被排除时为零值。
	RenderEnd    time.Time
	HasRenderEnd bool
	// ManualEnd 为 true 表示结束时间写成了 YYYY-MM-DD，
	// 这会禁用 `excludes` 扩展（ganttDb.checkTaskDates）。
	ManualEnd bool

	Active    bool
	Done      bool
	Crit      bool
	Milestone bool
	Vert      bool

	// Order 是条形所在的行；垂直标记为 -1。
	Order   int
	Classes []string
	Link    string
}

// Diagram 是一张解析后的 Gantt 图表。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	DateFormat   string
	AxisFormat   string
	TickInterval string
	TodayMarker  string

	Includes []string
	Excludes []string

	Weekday           string
	Weekend           string
	InclusiveEndDates bool
	TopAxis           bool
	DisplayMode       string

	Sections []string
	Tasks    []*Task
	Links    map[string]string

	// Width 是图表宽度（像素）；0 表示 DefaultWidth。
	Width float64
	// Now 是 today line 以及无法解析的 `after` 日期所用的“今天”；
	// 零值表示 time.Now()。
	Now time.Time
}

// now 返回参考日期。
func (d *Diagram) now() time.Time {
	if d.Now.IsZero() {
		return time.Now()
	}
	return d.Now
}

// today 返回参考日期的午夜时刻，等同 ganttDb 的
// `today.setHours(0, 0, 0, 0)`。
func (d *Diagram) today() time.Time {
	n := d.now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.Local)
}

var durationRe = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)([Mdhmswy]|ms)$`)

// rawTask 是日期尚未解析的任务。
type rawTask struct {
	id, text, section string
	line              int

	startDate string // start 为前一个任务的结束时间时为空串
	prevID    string // 前一个任务的 id，用于 startDate == "" 的情形
	endData   string

	active, done, crit, milestone, vert bool

	order int

	processed    bool
	start, end   time.Time
	manualEnd    bool
	renderEnd    time.Time
	hasRenderEnd bool

	link string
	err  error
}

type parseState struct {
	d       *Diagram
	raw     []*rawTask
	byID    map[string]int
	section string
	lastID  string
	taskCnt int
	lastOrd int
}

// Parse 读取一张 Mermaid Gantt 图表。每个错误都携带它来自的
// 从 1 开始的行号。
func Parse(src string) (*Diagram, error) {
	st := &parseState{
		d: &Diagram{
			Weekday: "sunday",
			Weekend: "saturday",
			TopAxis: false,
			Links:   map[string]string{},
		},
		byID: map[string]int{},
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")

	i := skipFrontMatter(lines, 0)
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) {
		return nil, fmt.Errorf("gantt: line 1: expected %q keyword", "gantt")
	}
	head := strings.TrimSpace(lines[i])
	kw, rest := cutWord(head)
	if !strings.EqualFold(kw, "gantt") {
		return nil, fmt.Errorf("gantt: line %d: expected %q keyword, got %q", i+1, "gantt", head)
	}
	if rest != "" {
		if err := st.statement(rest, i+1); err != nil {
			return nil, err
		}
	}

	for i++; i < len(lines); i++ {
		line := lines[i]
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "%%{") {
			// 多行指令：跳到结束的 `}%%`。
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(t), "accdescr") && strings.Contains(t, "{") {
			body, next, err := accDescrBlock(lines, i)
			if err != nil {
				return nil, fmt.Errorf("gantt: line %d: %w", i+1, err)
			}
			st.d.AccDescr = body
			i = next
			continue
		}
		if err := st.statement(t, i+1); err != nil {
			return nil, err
		}
	}
	if err := st.compile(); err != nil {
		return nil, err
	}
	return st.d, nil
}

// statement 处理一行非空语句。
func (st *parseState) statement(line string, n int) error {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "%%") {
		return nil
	}
	lower := strings.ToLower(t)

	// 裸指令。
	switch {
	case lower == "gantt":
		return nil
	case lower == "inclusiveenddates":
		st.d.InclusiveEndDates = true
		return nil
	case lower == "topaxis":
		st.d.TopAxis = true
		return nil
	}
	if v, ok := cutKeyword(t, "inclusiveEndDates"); ok {
		st.d.InclusiveEndDates = parseBool(v, true)
		return nil
	}
	if v, ok := cutKeyword(t, "topAxis"); ok {
		st.d.TopAxis = parseBool(v, false)
		return nil
	}
	if v, ok := cutKeyword(t, "displayMode"); ok {
		st.d.DisplayMode = strings.TrimSpace(v)
		return nil
	}
	if v, ok := cutKeyword(t, "dateFormat"); ok {
		st.d.DateFormat = strings.TrimSpace(v)
		return nil
	}
	if v, ok := cutKeyword(t, "axisFormat"); ok {
		st.d.AxisFormat = strings.TrimSpace(v)
		return nil
	}
	if v, ok := cutKeyword(t, "tickInterval"); ok {
		st.d.TickInterval = strings.TrimSpace(v)
		return nil
	}
	if v, ok := cutKeyword(t, "todayMarker"); ok {
		st.d.TodayMarker = strings.TrimSpace(v)
		return nil
	}
	if v, ok := cutKeyword(t, "excludes"); ok {
		st.d.Excludes = mergeTokens(st.d.Excludes, v)
		return nil
	}
	if v, ok := cutKeyword(t, "includes"); ok {
		st.d.Includes = mergeTokens(st.d.Includes, v)
		return nil
	}
	if v, ok := cutKeyword(t, "weekday"); ok {
		day := strings.ToLower(strings.TrimSpace(v))
		if !validWeekday(day) {
			return fmt.Errorf("gantt: line %d: unknown weekday %q", n, day)
		}
		st.d.Weekday = day
		return nil
	}
	if v, ok := cutKeyword(t, "weekend"); ok {
		day := strings.ToLower(strings.TrimSpace(v))
		if day != "friday" && day != "saturday" {
			return fmt.Errorf("gantt: line %d: weekend must be friday or saturday, got %q", n, day)
		}
		st.d.Weekend = day
		return nil
	}
	if v, ok := cutKeyword(t, "title"); ok {
		st.d.Title = strings.TrimSpace(v)
		return nil
	}
	if v, ok := cutKeyword(t, "section"); ok {
		name := strings.TrimSpace(v)
		st.d.Sections = append(st.d.Sections, name)
		st.section = name
		return nil
	}
	if v, ok := cutKeyword(t, "accTitle"); ok {
		st.d.AccTitle = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), ":"))
		return nil
	}
	if v, ok := cutKeyword(t, "accDescr"); ok {
		st.d.AccDescr = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), ":"))
		return nil
	}
	if v, ok := cutKeyword(t, "click"); ok {
		return st.click(v, n)
	}

	// 任务："<text> : <data>"。
	idx := strings.IndexByte(t, ':')
	if idx < 0 {
		return fmt.Errorf("gantt: line %d: %q is neither a known directive nor a task (expected \"task : data\")", n, t)
	}
	text := strings.TrimSpace(t[:idx])
	data := t[idx+1:]
	if cut := strings.IndexAny(data, "#;"); cut >= 0 {
		data = data[:cut]
	}
	if text == "" {
		return fmt.Errorf("gantt: line %d: task is missing its description", n)
	}
	return st.addTask(text, strings.TrimSpace(data), n)
}

// click 解析 `click <id> [href|call ...]`；只保留链接目标。
func (st *parseState) click(rest string, n int) error {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return fmt.Errorf("gantt: line %d: click needs a task id", n)
	}
	id := fields[0]
	if idx := strings.Index(rest, "href"); idx >= 0 {
		link := strings.TrimSpace(rest[idx+len("href"):])
		link = strings.Trim(link, `"`)
		if link != "" {
			st.d.Links[id] = link
			if t := st.lookup(id); t != nil {
				t.link = link
			}
		}
	}
	return nil
}

// addTask 追加一个 rawTask，对应 ganttDb.addTask + parseData。
func (st *parseState) addTask(text, data string, n int) error {
	fields := strings.Split(data, ",")

	rt := &rawTask{section: st.section, text: text, line: n}
	// 连续的前导标签（getTaskTags）。
	for len(fields) > 0 {
		tag := strings.TrimSpace(strings.ToLower(fields[0]))
		known := true
		switch tag {
		case "active":
			rt.active = true
		case "done":
			rt.done = true
		case "crit":
			rt.crit = true
		case "milestone":
			rt.milestone = true
		case "vert":
			rt.vert = true
		default:
			known = false
		}
		if !known {
			break
		}
		fields = fields[1:]
	}
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}

	switch len(fields) {
	case 1:
		rt.id = st.nextID("")
		rt.prevID = st.lastID
		rt.endData = fields[0]
	case 2:
		rt.id = st.nextID("")
		rt.prevID = st.lastID
		rt.startDate = fields[0]
		rt.endData = fields[1]
	case 3:
		rt.id = st.nextID(fields[0])
		rt.prevID = st.lastID
		rt.startDate = fields[1]
		rt.endData = fields[2]
	case 0:
		rt.id = st.nextID("")
		rt.prevID = st.lastID
	default:
		return fmt.Errorf("gantt: line %d: too many task fields (%d); expected \"[id,] start, end\"", n, len(fields))
	}
	if rt.vert {
		rt.order = -1
	} else {
		rt.order = st.lastOrd
		st.lastOrd++
	}

	st.lastID = rt.id
	st.byID[rt.id] = len(st.raw)
	st.raw = append(st.raw, rt)
	return nil
}

func (st *parseState) nextID(id string) string {
	if id != "" {
		return id
	}
	st.taskCnt++
	return "task" + strconv.Itoa(st.taskCnt)
}

// compile 解析开始/结束日期，并像 ganttDb.getTasks 那样重试，
// 因为 `after` 可能指向后面才定义的任务。
func (st *parseState) compile() error {
	for pass := 0; pass < 10; pass++ {
		all := true
		for _, rt := range st.raw {
			if rt.processed {
				continue
			}
			st.compileTask(rt)
			if !rt.processed {
				all = false
			}
		}
		if all {
			break
		}
	}
	for _, rt := range st.raw {
		if rt.err != nil {
			return fmt.Errorf("gantt: line %d: %w", rt.line, rt.err)
		}
		if !rt.processed {
			return fmt.Errorf("gantt: line %d: could not resolve the start date of task %q (unknown or cyclic `after` reference)", rt.line, rt.id)
		}
	}

	d := st.d
	for _, rt := range st.raw {
		task := &Task{
			ID:           rt.id,
			Text:         rt.text,
			Section:      rt.section,
			Start:        rt.start,
			End:          rt.end,
			RenderEnd:    rt.renderEnd,
			HasRenderEnd: rt.hasRenderEnd,
			ManualEnd:    rt.manualEnd,
			Active:       rt.active,
			Done:         rt.done,
			Crit:         rt.crit,
			Milestone:    rt.milestone,
			Vert:         rt.vert,
			Order:        rt.order,
			Link:         rt.link,
		}
		if l, ok := d.Links[rt.id]; ok {
			task.Link = l
			task.Classes = append(task.Classes, "clickable")
		}
		d.Tasks = append(d.Tasks, task)
	}
	return nil
}

func (st *parseState) compileTask(rt *rawTask) {
	if rt.startDate == "" {
		// Start 是前一个任务的结束时间。
		if rt.prevID == "" {
			rt.start = st.d.today()
		} else {
			prev := st.lookup(rt.prevID)
			if prev == nil || !prev.processed {
				return
			}
			rt.start = prev.end
		}
	} else {
		start, err := st.startDate(rt.startDate)
		if err != nil {
			rt.err = err
			return
		}
		rt.start = start
	}
	rt.end = st.endDate(rt.start, rt.endData)
	rt.manualEnd = isISODate(rt.endData)
	rt.processed = true
	st.fixTaskDates(rt)
}

// lookup 返回指定 id 的任务，找不到则为 nil。
func (st *parseState) lookup(id string) *rawTask {
	if i, ok := st.byID[id]; ok && i < len(st.raw) {
		return st.raw[i]
	}
	return nil
}

// startDate 移植自 getStartDate。
func (st *parseState) startDate(str string) (time.Time, error) {
	str = strings.TrimSpace(str)
	format := strings.TrimSpace(st.d.DateFormat)
	if format == "x" || format == "X" {
		if v, err := strconv.ParseInt(str, 10, 64); err == nil {
			if format == "X" {
				return time.Unix(v, 0).In(time.Local), nil
			}
			return time.UnixMilli(v).In(time.Local), nil
		}
	}
	if ids, ok := afterIDs(str, "after"); ok {
		var latest *rawTask
		for _, id := range ids {
			task := st.lookup(id)
			if task == nil || !task.processed {
				continue
			}
			if latest == nil || task.end.After(latest.end) {
				latest = task
			}
		}
		if latest != nil {
			return latest.end, nil
		}
		return st.d.today(), nil
	}
	if t, ok := parseDayjs(str, format); ok {
		return t, nil
	}
	if t, ok := fallbackDate(str); ok {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid date: %q", str)
}

// endDate 移植自 getEndDate。
func (st *parseState) endDate(prev time.Time, str string) time.Time {
	str = strings.TrimSpace(str)
	format := strings.TrimSpace(st.d.DateFormat)

	if ids, ok := afterIDs(str, "until"); ok {
		var earliest *rawTask
		for _, id := range ids {
			task := st.lookup(id)
			if task == nil || !task.processed {
				continue
			}
			if earliest == nil || task.start.Before(earliest.start) {
				earliest = task
			}
		}
		if earliest != nil {
			return earliest.start
		}
		return st.d.today()
	}
	if t, ok := parseDayjs(str, format); ok {
		if st.d.InclusiveEndDates {
			t = t.AddDate(0, 0, 1)
		}
		return t
	}
	if value, unit, ok := parseDuration(str); ok {
		return addDuration(prev, value, unit)
	}
	// 既不是日期也不是时长：mermaid 会警告并保留零时长。
	return prev
}

// fixTaskDates 移植自 checkTaskDates + fixTaskDates：被排除的天把结束时间
// 向右推，而条形仍绘制到原来的结束时间。
func (st *parseState) fixTaskDates(rt *rawTask) {
	if len(st.d.Excludes) == 0 || rt.manualEnd {
		return
	}
	start := rt.start.AddDate(0, 0, 1)
	end := rt.end
	maxEnd := end.AddDate(0, 0, 10000)
	invalid := false
	var renderEnd time.Time
	for !start.After(end) {
		if !invalid {
			renderEnd = end
		}
		invalid = st.d.isInvalidDate(start)
		if invalid {
			end = end.AddDate(0, 0, 1)
			if end.After(maxEnd) {
				return
			}
		}
		start = start.AddDate(0, 0, 1)
	}
	rt.end = end
	rt.renderEnd = renderEnd
	rt.hasRenderEnd = !renderEnd.IsZero()
}

// isInvalidDate 移植自 ganttDb.isInvalidDate。
func (d *Diagram) isInvalidDate(t time.Time) bool {
	format := strings.TrimSpace(d.DateFormat)
	formatted := ""
	if format != "" {
		formatted = formatDayjs(t, format)
	}
	dateOnly := formatDayjs(t, "YYYY-MM-DD")
	if contains(d.Includes, formatted) || contains(d.Includes, dateOnly) {
		return false
	}
	startDay := weekendStart(d.Weekend)
	if contains(d.Excludes, "weekends") && (isoWeekday(t) == startDay || isoWeekday(t) == startDay+1) {
		return true
	}
	if contains(d.Excludes, strings.ToLower(formatDayjs(t, "dddd"))) {
		return true
	}
	return contains(d.Excludes, formatted) || contains(d.Excludes, dateOnly)
}

// --- 辅助函数 --------------------------------------------------------------

func skipFrontMatter(lines []string, i int) int {
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i < len(lines) && strings.TrimSpace(lines[i]) == "---" {
		for i++; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				return i + 1
			}
		}
	}
	return i
}

// cutWord 切出第一个以空白分隔的词。
func cutWord(s string) (word, rest string) {
	s = strings.TrimSpace(s)
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i], s[i:]
		}
	}
	return s, ""
}

// cutKeyword 在 s 开头按大小写不敏感匹配 `keyword`，
// 其后紧跟空白，并返回去空白后的剩余部分。
func cutKeyword(s, keyword string) (string, bool) {
	if len(s) < len(keyword) || !strings.EqualFold(s[:len(keyword)], keyword) {
		return "", false
	}
	rest := s[len(keyword):]
	if rest == "" {
		return "", false
	}
	if rest[0] != ' ' && rest[0] != '\t' && !(rest[0] == ':' && keywordIsColonForm(keyword)) {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(rest, ":")), true
}

// keywordIsColonForm 报告关键字是否也接受 `keyword: value`
// 形式（accTitle 和 accDescr 接受）。
func keywordIsColonForm(keyword string) bool {
	switch strings.ToLower(keyword) {
	case "acctitle", "accdescr":
		return true
	}
	return false
}

func parseBool(s string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on", "":
		return true
	case "false", "no", "off":
		return false
	}
	return def
}

func validWeekday(day string) bool {
	switch day {
	case "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday":
		return true
	}
	return false
}

// mergeTokens 移植自 ganttDb.mergeTokens：转小写，按空格/逗号拆分，
// 去重并保持顺序。
func mergeTokens(existing []string, txt string) []string {
	out := append([]string{}, existing...)
	seen := map[string]bool{}
	for _, t := range out {
		seen[t] = true
	}
	for _, tok := range strings.FieldsFunc(strings.ToLower(txt), func(r rune) bool {
		return r == ' ' || r == '\t' || r == ','
	}) {
		if tok == "" || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func weekendStart(weekend string) int {
	if weekend == "friday" {
		return 5
	}
	return 6
}

func isoWeekday(t time.Time) int {
	wd := int(t.Weekday())
	if wd == 0 {
		return 7
	}
	return wd
}

// afterIDs 返回 `after a b` / `until a b` 语句中的 id。
func afterIDs(s, keyword string) ([]string, bool) {
	if !strings.HasPrefix(strings.ToLower(s), keyword+" ") && !strings.HasPrefix(strings.ToLower(s), keyword+"\t") {
		return nil, false
	}
	rest := strings.TrimSpace(s[len(keyword):])
	var ids []string
	for _, f := range strings.Fields(rest) {
		ids = append(ids, f)
	}
	if len(ids) == 0 {
		return nil, false
	}
	return ids, true
}

// parseDuration 移植自 ganttDb.parseDuration。
func parseDuration(s string) (float64, string, bool) {
	m := durationRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, "", false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, "", false
	}
	return v, m[2], true
}

// addDuration 移植 dayjs.add 对 gantt 时长的处理。
func addDuration(t time.Time, value float64, unit string) time.Time {
	switch unit {
	case "ms":
		return t.Add(time.Duration(value * float64(time.Millisecond)))
	case "s":
		return t.Add(time.Duration(value * float64(time.Second)))
	case "m":
		return t.Add(time.Duration(value * float64(time.Minute)))
	case "h":
		return t.Add(time.Duration(value * float64(time.Hour)))
	case "d":
		if value == math.Trunc(value) {
			return t.AddDate(0, 0, int(value))
		}
		return t.Add(time.Duration(value * float64(24*time.Hour)))
	case "w":
		if value == math.Trunc(value) {
			return t.AddDate(0, 0, 7*int(value))
		}
		return t.Add(time.Duration(value * float64(7*24*time.Hour)))
	case "M":
		return addMonths(t, int(value))
	case "y":
		return addMonths(t, 12*int(value))
	}
	return t
}

// addMonths 按 dayjs 的方式加整月并夹紧日期
// （2014-01-31 + 1M = 2014-02-28）。
func addMonths(t time.Time, months int) time.Time {
	y, m, d := t.Date()
	total := int(m) - 1 + months
	year := y + total/12
	month := total % 12
	if month < 0 {
		month += 12
		year--
	}
	lastDay := time.Date(year, time.Month(month)+2, 0, 0, 0, 0, 0, t.Location()).Day()
	if d > lastDay {
		d = lastDay
	}
	return time.Date(year, time.Month(month)+1, d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

// isISODate 报告 s 是否是普通的 YYYY-MM-DD 日期，mermaid 用它
// 判断任务是否有手动结束日期。
func isISODate(s string) bool {
	_, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(s), time.Local)
	return err == nil
}

// fallbackDate 模拟 `new Date(str)`，覆盖图中会出现的
// 少数几种形式（也是 Chrome 接受的形式）。
func fallbackDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	layouts := []string{
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02",
		"01/02/2006",
		"Jan 2, 2006",
		"January 2, 2006",
		"2 Jan 2006",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// accDescrBlock 从 start 索引处读取一个 `accDescr { ... }` 块。
func accDescrBlock(lines []string, start int) (string, int, error) {
	line := lines[start]
	body := line[strings.Index(line, "{")+1:]
	var parts []string
	if idx := strings.Index(body, "}"); idx >= 0 {
		parts = append(parts, body[:idx])
		return strings.TrimSpace(strings.Join(parts, "\n")), start, nil
	}
	if s := strings.TrimSpace(body); s != "" {
		parts = append(parts, s)
	}
	for i := start + 1; i < len(lines); i++ {
		if idx := strings.Index(lines[i], "}"); idx >= 0 {
			if s := strings.TrimSpace(lines[i][:idx]); s != "" {
				parts = append(parts, s)
			}
			return strings.TrimSpace(strings.Join(parts, "\n")), i, nil
		}
		if s := strings.TrimSpace(lines[i]); s != "" {
			parts = append(parts, s)
		}
	}
	return "", len(lines) - 1, fmt.Errorf("unterminated accDescr block")
}
