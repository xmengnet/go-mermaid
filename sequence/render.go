package sequence

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 即使没有 ":wrap:"，超过这些宽度的文本也会换行。Mermaid 只在
// 明确要求时才换行；给很长的标签折行可以避免一句话撑开整张图，
// 而且对标签本来就放得下的图毫无影响。
const (
	maxMessageTextWidth = 260.0
	maxNoteTextWidth    = 220.0
	maxActorLabelWidth  = 200.0
)

// config 对应 mermaid 的时序图选项，默认值取自 mermaid 12.4.1
// （schemas/config.schema.yaml，SequenceDiagramConfig）。
type config struct {
	activationWidth float64
	diagramMarginX  float64
	diagramMarginY  float64
	actorMargin     float64
	width           float64
	height          float64
	boxMargin       float64
	boxTextMargin   float64
	noteMargin      float64
	bottomMarginAdj float64
	wrapPadding     float64
	labelBoxWidth   float64
	labelBoxHeight  float64
	mirrorActors    bool

	actorFontSize   float64
	noteFontSize    float64
	messageFontSize float64
}

func defaultConfig(th render.Theme) config {
	base := th.FontSize
	if base <= 0 {
		base = 13
	}
	// mermaid 的默认值：actor 与 Note 标签为 14，消息为 16，
	// 正文字号为 13px。
	return config{
		activationWidth: 10,
		diagramMarginX:  50,
		diagramMarginY:  10,
		actorMargin:     50,
		width:           150,
		height:          65,
		boxMargin:       10,
		boxTextMargin:   5,
		noteMargin:      10,
		bottomMarginAdj: 1,
		wrapPadding:     10,
		labelBoxWidth:   50,
		labelBoxHeight:  20,
		mirrorActors:    true,
		actorFontSize:   base + 1,
		noteFontSize:    base + 1,
		messageFontSize: base + 3,
	}
}

// palette 保存渲染器需要的全部颜色，由 render.Theme 映射而来，
// 使图表跟随应用的浅色或深色外观。
type palette struct {
	actorFill, actorStroke, actorText string
	lineStroke, lineText              string
	noteFill, noteStroke, noteText    string
	activationFill, activationStroke  string
	groupFill, groupStroke, groupText string
	labelFill, labelStroke, labelText string
	loopStroke                        string
	numberText                        string
	labelBg                           string
}

func paletteFor(th render.Theme) palette {
	p := palette{
		actorFill:        th.NodeFill,
		actorStroke:      th.NodeStroke,
		actorText:        th.NodeText,
		lineStroke:       th.LineStroke,
		lineText:         th.LineText,
		activationFill:   th.ClusterFill,
		activationStroke: th.NodeStroke,
		groupFill:        th.ClusterFill,
		groupStroke:      th.ClusterStroke,
		groupText:        th.ClusterText,
		labelFill:        th.NodeFill,
		labelStroke:      th.ClusterStroke,
		labelText:        th.LineText,
		loopStroke:       th.ClusterStroke,
		numberText:       "#ffffff",
		labelBg:          th.LineLabelBg,
		// mermaid 的经典 Note 在浅色与深色下都是暖黄色；深色变体
		// 保留色相，只降低亮度。
		noteFill:   "#fff5ad",
		noteStroke: "#aaaa33",
		noteText:   "#333333",
	}
	if th.Dark {
		p.noteFill, p.noteStroke, p.noteText = "#3a3320", "#8a7c3a", "#e6edf3"
		p.numberText = "#161b22"
	}
	if p.actorFill == "" {
		p.actorFill = "#ececff"
	}
	if p.lineStroke == "" {
		p.lineStroke = "#333333"
	}
	return p
}

// partGeo 是一个 participant 的几何数据。
type partGeo struct {
	p               *Participant
	lines           []string
	x, w, h, margin float64
	topY            float64 // 顶部方框的 y 坐标
	bottomY         float64 // 底部镜像方框的 y 坐标
	lifeTop         float64
	lifeBottom      float64
	createdY        float64 // 除非该 participant 由某条消息创建，否则为 NaN
	destroyedY      float64 // 除非已被销毁，否则为 NaN
}

// blockGeo 是一个控制结构的几何数据。
type blockGeo struct {
	b        *Block
	startx   float64
	starty   float64
	stopx    float64
	stopy    float64
	sections []sectionGeo
	title    []string
	fill     string
}

type sectionGeo struct {
	y     float64
	lines []string
}

// actGeo 是一个尚未关闭的激活条。
type actGeo struct {
	actor  string
	startx float64
	starty float64
	stopx  float64
}

// msgGeom 是一条消息的 x 方向几何数据与折行后的标签，
// 由测量阶段和布局阶段共用，以保证两者结果一致。
type msgGeom struct {
	startx, stopx        float64
	fromBounds, toBounds float64
	lines                []string
	textW, textH         float64
}

// noteGeom 是一个 Note 的方框几何数据与折行后的标签。
type noteGeom struct {
	startx, width float64
	lines         []string
	textH         float64
}

// --- draw operations（绘制操作） ------------------------------------------------------

type boxOp struct {
	x, y, w, h float64
	lines      []string
	actor      bool
}

type lineOp struct {
	x1, y1, x2, y2 float64
	color          string
	width          float64
}

type actOp struct {
	x, y, w, h float64
}

type noteOp struct {
	x, y, w, h float64
	lines      []string
}

type msgOp struct {
	m     *Message
	g     *msgGeom
	lineY float64
	num   string
}

type rectOp struct {
	x, y, w, h float64
	fill       string
}

type groupOp struct {
	g          *Group
	x, y, w, h float64
	title      []string
}

type ops struct {
	groups    []groupOp
	rects     []rectOp
	lifelines []lineOp
	boxes     []boxOp // 顶部一行
	acts      []actOp
	blocks    []*blockGeo
	notes     []noteOp
	messages  []msgOp
	footers   []boxOp
}

// --- layout（布局） ---------------------------------------------------------------

type layout struct {
	d   *Diagram
	th  render.Theme
	c   config
	col palette

	parts []partGeo
	idx   map[string]int

	vpos float64
	bx0  float64
	by0  float64
	bx1  float64
	by1  float64

	stack []*blockGeo
	acts  []*actGeo

	msgs       map[*Message]*msgGeom
	notes      map[*Note]*noteGeom
	blockWidth map[*Block]float64

	seqIndex float64
	seqStep  float64
	seqOn    bool

	o ops
}

// Render 完成图表布局，并返回它的 SVG 文档。
//
// 绘制沿用 Mermaid 时序图的经典外观：participant 方框及其底部镜像、
// 虚线生命线、经典黄色的 Note、把关键字写在切角标签框里的控制结构
// 边框、激活条，以及 mermaid 的箭头。颜色全部取自 th。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("sequence: nil diagram")
	}
	if d.Direction != "" && d.Direction != LeftToRight {
		return "", fmt.Errorf("sequence: unsupported direction %q (only %q)", string(d.Direction), string(LeftToRight))
	}
	l := &layout{
		d:          d,
		th:         th,
		c:          defaultConfig(th),
		col:        paletteFor(th),
		idx:        d.index(),
		msgs:       map[*Message]*msgGeom{},
		notes:      map[*Note]*noteGeom{},
		blockWidth: map[*Block]float64{},
		bx0:        math.Inf(1),
		by0:        math.Inf(1),
		bx1:        math.Inf(-1),
		by1:        math.Inf(-1),
	}
	l.prepare()
	l.prepass()
	l.walk(d.stream())
	l.footer()
	l.buildGroups()
	return l.svg(), nil
}

func (d *Diagram) stream() []Item {
	if len(d.Items) > 0 {
		return d.Items
	}
	// 手工构造的图表可能只填了这些扁平切片；这里按顺序合并它们。
	all := make([]Item, 0, len(d.Messages)+len(d.Notes)+len(d.Blocks))
	for _, m := range d.Messages {
		all = append(all, m)
	}
	for _, n := range d.Notes {
		all = append(all, n)
	}
	for _, b := range d.Blocks {
		all = append(all, b)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].itemOrder() < all[j].itemOrder() })
	return all
}

func (l *layout) actorStyle() render.TextStyle {
	return render.TextStyle{Family: l.th.FontFamily, Size: l.c.actorFontSize, Color: l.col.actorText}
}

func (l *layout) messageStyle() render.TextStyle {
	return render.TextStyle{Family: l.th.FontFamily, Size: l.c.messageFontSize, Color: l.col.lineText}
}

func (l *layout) noteStyle() render.TextStyle {
	return render.TextStyle{Family: l.th.FontFamily, Size: l.c.noteFontSize, Color: l.col.noteText}
}

func styleOf(st render.TextStyle) text.Style {
	return text.Style{Family: st.Family, Size: st.Size, Bold: st.Bold}
}

// wrapLabel 按 maxWidth 对 s 折行，并保留显式的换行符。
func (l *layout) wrapLabel(s string, st render.TextStyle, maxWidth float64) []string {
	if s == "" {
		return nil
	}
	ts := styleOf(st)
	if maxWidth <= 0 || text.Measure(s, ts) <= maxWidth {
		return strings.Split(s, "\n")
	}
	return text.Wrap(s, ts, maxWidth)
}

// --- participant 预处理（对应 sequenceRenderer.calculateActorMargins） -----

func (l *layout) prepare() {
	if len(l.d.Participants) == 0 {
		return
	}
	l.parts = make([]partGeo, len(l.d.Participants))
	for i, p := range l.d.Participants {
		g := &l.parts[i]
		g.p = p
		g.lines = l.wrapLabel(p.Label, l.actorStyle(), maxActorLabelWidth)
		tw, _ := text.MeasureLines(g.lines, styleOf(l.actorStyle()))
		g.w = math.Max(l.c.width, tw+2*l.c.wrapPadding)
		g.h = l.c.height
		g.margin = l.c.actorMargin
		g.createdY = math.NaN()
		g.destroyedY = math.NaN()
	}

	for id, width := range l.messageWidths() {
		i, ok := l.idx[id]
		if !ok {
			continue
		}
		g := &l.parts[i]
		nextW := 0.0
		if i+1 < len(l.parts) {
			nextW = l.parts[i+1].w
		}
		g.margin = math.Max(width+l.c.actorMargin-g.w/2-nextW/2, l.c.actorMargin)
	}

	prevWidth, prevMargin, maxH := 0.0, 0.0, 0.0
	for i := range l.parts {
		g := &l.parts[i]
		g.x = prevWidth + prevMargin
		prevWidth += g.w + prevMargin
		prevMargin = g.margin
		maxH = math.Max(maxH, g.h)
	}

	// "box ... end" 分组需要在顶部一行之上为标题留出空间。
	top := 0.0
	hasGroup, hasTitle := false, false
	for _, g := range l.d.Groups {
		hasGroup = true
		if g.Label != "" {
			hasTitle = true
		}
	}
	if hasGroup {
		top = l.c.boxMargin
		if hasTitle {
			top += l.groupTitleHeight()
		}
	}

	for i := range l.parts {
		g := &l.parts[i]
		g.topY = top
		g.lifeTop = top + l.lifelineOffset(g)
		l.union(g.x, top, g.x+g.w, top+g.h)
	}
	l.vpos = top + maxH
}

func (l *layout) groupTitleHeight() float64 {
	_, h := text.MeasureLines([]string{"X"}, styleOf(l.actorStyle()))
	return h
}

// lifelineOffset 是生命线离开顶部方框的位置：participant 取方框底部，
// actor 取小人图形的脚底。
func (l *layout) lifelineOffset(g *partGeo) float64 {
	if g.p.Kind == KindActor {
		return 80
	}
	return g.h
}

// messageWidths 对应 getMaxMessageWidthPerActor：actor 的边距会随着
// 需要在它旁边腾出空间的最宽那条消息而增大。
func (l *layout) messageWidths() map[string]float64 {
	out := map[string]float64{}
	msgStyle := l.messageStyle()
	noteStyle := l.noteStyle()
	add := func(id string, w float64) {
		if id == "" {
			return
		}
		if w > out[id] {
			out[id] = w
		}
	}
	walkItems(l.d.stream(), func(it Item) {
		var from, to string
		var note *Note
		var body string
		var st render.TextStyle
		switch v := it.(type) {
		case *Message:
			from, to, body, st = v.From, v.To, v.Text, msgStyle
		case *Note:
			if len(v.Actors) == 0 {
				return
			}
			note = v
			from = v.Actors[0]
			to = v.Actors[len(v.Actors)-1]
			body, st = v.Text, noteStyle
		default:
			return
		}
		ti, ok := l.idx[to]
		if !ok {
			return
		}
		if _, ok := l.idx[from]; !ok {
			return
		}
		prev, next := l.neighbours(ti)
		if note != nil && note.Placement == NoteLeftOf && prev == "" {
			return
		}
		if note != nil && note.Placement == NoteRightOf && next == "" {
			return
		}
		limit := maxMessageTextWidth
		if note != nil {
			limit = maxNoteTextWidth
		}
		lines := l.wrapLabel(body, st, maxWidthFor(st, body, limit))
		w, _ := text.MeasureLines(lines, styleOf(st))
		width := w + 2*l.c.wrapPadding

		switch {
		case note == nil && from == next:
			add(to, width)
		case note == nil && from == prev:
			add(from, width)
		case note == nil && from == to:
			add(from, width/2)
			add(to, width/2)
		case note != nil && note.Placement == NoteRightOf:
			add(from, width)
		case note != nil && note.Placement == NoteLeftOf:
			add(prev, width)
		case note != nil && note.Placement == NoteOver:
			if prev != "" {
				add(prev, width/2)
			}
			if next != "" {
				add(from, width/2)
			}
		}
	})
	return out
}

func maxWidthFor(st render.TextStyle, s string, limit float64) float64 {
	if text.Measure(s, styleOf(st)) > limit {
		return limit
	}
	return 0
}

func (l *layout) neighbours(i int) (prev, next string) {
	if i > 0 {
		prev = l.parts[i-1].p.ID
	}
	if i+1 < len(l.parts) {
		next = l.parts[i+1].p.ID
	}
	return prev, next
}

func walkItems(items []Item, fn func(Item)) {
	for _, it := range items {
		fn(it)
		if b, ok := it.(*Block); ok {
			walkItems(b.Items, fn)
		}
	}
}

// --- activations（激活条） ----------------------------------------------------------

// activationBounds 对应 sequenceRenderer.activationBounds：该 actor 打开的
// 全部激活条的最大延展范围，没有激活条时取生命线本身。
func (l *layout) activationBounds(id string) (left, right float64) {
	i, ok := l.idx[id]
	if !ok {
		return 0, 0
	}
	g := &l.parts[i]
	left = g.x + g.w/2 - 1
	right = g.x + g.w/2 + 1
	for _, a := range l.acts {
		if a.actor != id {
			continue
		}
		left = math.Min(left, a.startx)
		right = math.Max(right, a.stopx)
	}
	return left, right
}

func (l *layout) newActivation(actor string) *actGeo {
	i, ok := l.idx[actor]
	if !ok {
		return &actGeo{actor: actor, startx: math.NaN()}
	}
	g := &l.parts[i]
	stacked := 0
	for _, a := range l.acts {
		if a.actor == actor {
			stacked++
		}
	}
	x := g.x + g.w/2 + float64(stacked-1)*l.c.activationWidth/2
	return &actGeo{actor: actor, startx: x, starty: l.vpos + 2, stopx: x + l.c.activationWidth}
}

func (l *layout) endActivation(actor string) *actGeo {
	for i := len(l.acts) - 1; i >= 0; i-- {
		if l.acts[i].actor == actor {
			a := l.acts[i]
			l.acts = append(l.acts[:i], l.acts[i+1:]...)
			return a
		}
	}
	return nil
}

// --- message and note geometry（消息与 Note 的几何数据） -------------------------------------------

// buildMessageModel 对应 buildMessageModel：把 actor 的位置和当前打开的
// 激活条换算成一条消息的 x 跨度和它折行后的标签。
func (l *layout) buildMessageModel(m *Message) *msgGeom {
	fromLeft, fromRight := l.activationBounds(m.From)
	toLeft, toRight := l.activationBounds(m.To)
	toRightArrow := fromLeft <= toLeft

	startx, stopx := fromRight, toLeft
	if !toRightArrow {
		startx, stopx = fromLeft, toRight
	}
	adjust := func(v float64) float64 {
		if toRightArrow {
			return -v
		}
		return v
	}
	arrowToActivation := math.Abs(toLeft-toRight) > 2

	if m.From == m.To {
		stopx = startx
	} else {
		if m.Activate && !arrowToActivation {
			stopx += adjust(l.c.activationWidth/2 - 1)
		}
		if m.Kind.HasHead() {
			stopx += adjust(3)
		}
		switch m.Kind {
		case ArrowBidirectional, ArrowBidirectionalDotted:
			startx -= adjust(3)
		}
	}

	all := []float64{fromLeft, fromRight, toLeft, toRight}
	fromBounds, toBounds := all[0], all[0]
	for _, v := range all {
		fromBounds = math.Min(fromBounds, v)
		toBounds = math.Max(toBounds, v)
	}

	boundedWidth := math.Abs(startx - stopx)
	st := l.messageStyle()
	maxWidth := 0.0
	if m.Wrap && m.Text != "" {
		maxWidth = math.Max(boundedWidth+2*l.c.wrapPadding, l.c.width)
	} else if text.Measure(m.Text, styleOf(st)) > maxMessageTextWidth {
		maxWidth = maxMessageTextWidth
	}
	lines := l.wrapLabel(m.Text, st, maxWidth)
	tw, th := text.MeasureLines(lines, styleOf(st))

	return &msgGeom{
		startx: startx, stopx: stopx,
		fromBounds: fromBounds, toBounds: toBounds,
		lines: lines, textW: tw, textH: th,
	}
}

// noteModel 对应 buildNoteModel。
func (l *layout) noteModel(n *Note) *noteGeom {
	from := &l.parts[l.idx[n.Actors[0]]]
	to := from
	if len(n.Actors) > 1 {
		to = &l.parts[l.idx[n.Actors[len(n.Actors)-1]]]
	}
	st := l.noteStyle()
	maxWidth := maxWidthFor(st, n.Text, maxNoteTextWidth)
	lines := l.wrapLabel(n.Text, st, maxWidth)
	tw, _ := text.MeasureLines(lines, styleOf(st))

	g := &noteGeom{startx: from.x, lines: lines}
	switch {
	case n.Placement == NoteRightOf:
		g.width = math.Max(from.w/2+to.w/2, tw+2*l.c.noteMargin)
		g.startx = from.x + (from.w+l.c.actorMargin)/2
	case n.Placement == NoteLeftOf:
		g.width = math.Max(from.w/2+to.w/2, tw+2*l.c.noteMargin)
		g.startx = from.x - g.width + (from.w-l.c.actorMargin)/2
	case from == to:
		lines = l.wrapLabel(n.Text, st, math.Max(maxWidth, from.w-2*l.c.wrapPadding))
		tw, _ = text.MeasureLines(lines, styleOf(st))
		g.lines = lines
		g.width = math.Max(math.Max(from.w, l.c.width), tw+2*l.c.noteMargin)
		g.startx = from.x + (from.w-g.width)/2
	default:
		g.width = math.Abs(from.x+from.w/2-(to.x+to.w/2)) + l.c.actorMargin
		if from.x < to.x {
			g.startx = from.x + from.w/2 - l.c.actorMargin/2
		} else {
			g.startx = to.x + to.w/2 - l.c.actorMargin/2
		}
	}
	if n.Wrap && n.Text != "" {
		wrapped := l.wrapLabel(n.Text, st, g.width-2*l.c.wrapPadding)
		if len(wrapped) > 0 {
			g.lines = wrapped
		}
	}
	_, g.textH = text.MeasureLines(g.lines, styleOf(st))
	return g
}

// --- measuring pass（测量阶段，对应 calculateLoopBounds） --------------------------------

type blockAcc struct {
	from, to, width float64
}

func (l *layout) prepass() {
	if len(l.parts) == 0 {
		return
	}
	var stack []*blockAcc
	var blockStack []*Block
	accs := map[*Block]*blockAcc{}

	var walk func(items []Item)
	walk = func(items []Item) {
		for _, it := range items {
			switch v := it.(type) {
			case *Block:
				acc := &blockAcc{from: math.Inf(1), to: math.Inf(-1)}
				stack = append(stack, acc)
				blockStack = append(blockStack, v)
				accs[v] = acc
				walk(v.Items)
				stack = stack[:len(stack)-1]
				blockStack = blockStack[:len(blockStack)-1]
				l.blockWidth[v] = acc.width
				continue
			case *Activation:
				if v.Kind == Activate {
					l.acts = append(l.acts, l.newActivation(v.Actor))
				} else {
					l.endActivation(v.Actor)
				}
				continue
			case *Numbering, *Section:
				continue
			case *Message:
				if _, ok := l.idx[v.From]; !ok {
					continue
				}
				if _, ok := l.idx[v.To]; !ok {
					continue
				}
				g := l.buildMessageModel(v)
				l.msgs[v] = g
				if len(stack) == 0 || (g.startx == 0 && g.stopx == 0) {
					continue
				}
				for _, acc := range stack {
					if math.Abs(g.startx-g.stopx) < 0.001 {
						from, to := l.parts[l.idx[v.From]], l.parts[l.idx[v.To]]
						acc.from = math.Min(acc.from, math.Min(from.x-g.textW/2, from.x-from.w/2))
						acc.to = math.Max(acc.to, math.Max(to.x+g.textW/2, to.x+to.w/2))
					} else {
						acc.from = math.Min(acc.from, g.startx)
						acc.to = math.Max(acc.to, g.stopx)
					}
					acc.width = math.Max(acc.width, math.Abs(acc.to-acc.from)) - l.c.labelBoxWidth
				}
			case *Note:
				ok := true
				for _, id := range v.Actors {
					if _, found := l.idx[id]; !found {
						ok = false
					}
				}
				if !ok {
					continue
				}
				g := l.noteModel(v)
				l.notes[v] = g
				for _, acc := range stack {
					acc.from = math.Min(acc.from, g.startx)
					acc.to = math.Max(acc.to, g.startx+g.width)
					acc.width = math.Max(acc.width, math.Abs(acc.to-acc.from)) - l.c.labelBoxWidth
				}
			}
		}
	}
	walk(l.d.stream())
	l.acts = nil
}

// --- layout pass（布局阶段） ----------------------------------------------------------

func (l *layout) walk(items []Item) {
	for _, it := range items {
		switch v := it.(type) {
		case *Message:
			l.message(v)
		case *Note:
			l.note(v)
		case *Activation:
			l.activation(v)
		case *Numbering:
			l.numbering(v)
		case *Section:
			l.section(v)
		case *Block:
			l.block(v)
		}
	}
}

func (l *layout) message(m *Message) {
	if _, ok := l.idx[m.From]; !ok {
		return
	}
	if _, ok := l.idx[m.To]; !ok {
		return
	}
	g := l.msgs[m]
	if g == nil {
		g = l.buildMessageModel(m)
		l.msgs[m] = g
	}
	y0 := l.vpos
	l.bump(10)
	lineH := 0.0
	if n := len(g.lines); n > 0 {
		lineH = g.textH / float64(n)
	}
	l.bump(lineH)
	total := g.textH - 10

	var lineY float64
	if math.Abs(g.startx-g.stopx) < 0.001 {
		lineY = l.vpos + total
		total += l.c.boxMargin
		lineY = l.vpos + total
		total += 30
		dx := math.Max(g.textW/2, l.c.width/2)
		l.insert(g.startx-dx, l.vpos-10+total, g.stopx+dx, l.vpos+30+total)
	} else {
		total += l.c.boxMargin
		lineY = l.vpos + total
		l.insert(g.startx, lineY-10, g.stopx, lineY)
	}
	l.bump(total)
	l.insert(g.fromBounds, y0, g.toBounds, y0+lineH+total)

	// 被这条消息创建或销毁的 participant 会移动自己的方框：也就是位于
	// "create"/"destroy" 语句处或其后的第一条消息。
	for _, id := range [2]string{m.To, m.From} {
		p, ok := l.participant(id)
		if !ok {
			continue
		}
		g := &l.parts[l.idx[id]]
		if p.Created && m.Order >= p.createOrder && math.IsNaN(g.createdY) {
			g.createdY = lineY - g.h/2
		}
		if p.Destroyed && m.Order >= p.destroyOrder && math.IsNaN(g.destroyedY) {
			g.destroyedY = lineY
		}
	}

	op := msgOp{m: m, g: g, lineY: lineY}
	if l.seqOn {
		op.num = formatNumber(l.seqIndex)
		l.seqIndex = math.Round((l.seqIndex+l.seqStep)*100) / 100
	}
	l.o.messages = append(l.o.messages, op)
}

func (l *layout) participant(id string) (*Participant, bool) {
	i, ok := l.idx[id]
	if !ok {
		return nil, false
	}
	return l.parts[i].p, true
}

func formatNumber(f float64) string {
	if f == math.Trunc(f) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func (l *layout) note(n *Note) {
	for _, id := range n.Actors {
		if _, ok := l.idx[id]; !ok {
			return
		}
	}
	g := l.notes[n]
	if g == nil {
		g = l.noteModel(n)
		l.notes[n] = g
	}
	l.bump(l.c.boxMargin)
	y := l.vpos
	h := g.textH + 2*l.c.noteMargin
	l.bump(h)
	l.insert(g.startx, y, g.startx+g.width, y+h)
	l.o.notes = append(l.o.notes, noteOp{x: g.startx, y: y, w: g.width, h: h, lines: g.lines})
}

func (l *layout) activation(a *Activation) {
	if a.Kind == Activate {
		act := l.newActivation(a.Actor)
		if math.IsNaN(act.startx) {
			return
		}
		l.acts = append(l.acts, act)
		return
	}
	act := l.endActivation(a.Actor)
	if act == nil || math.IsNaN(act.startx) {
		return
	}
	if act.starty+18 > l.vpos {
		act.starty = l.vpos - 6
		l.vpos += 12
	}
	bottom := l.vpos
	l.insert(act.startx, bottom-10, act.stopx, bottom)
	l.o.acts = append(l.o.acts, actOp{x: act.startx, y: act.starty, w: act.stopx - act.startx, h: bottom - act.starty})
}

func (l *layout) numbering(n *Numbering) {
	if n.On {
		l.seqOn = true
		if n.Start != 0 {
			l.seqIndex = n.Start
		} else if l.seqIndex == 0 {
			l.seqIndex = 1
		}
		l.seqStep = n.Step
		if l.seqStep == 0 {
			l.seqStep = 1
		}
		return
	}
	l.seqOn = false
}

// blockTitle 计算块或分支折行后的标题。mermaid 会在知道边框有多宽
// 之后给文本加上方括号。
func (l *layout) blockTitle(label string, width float64) []string {
	if label == "" {
		return nil
	}
	st := l.messageStyle()
	if width <= 0 {
		return strings.Split(label, "\n")
	}
	if hasBreak(label) {
		lines := strings.Split(label, "\n")
		out := make([]string, len(lines))
		for i, line := range lines {
			out[i] = "[" + line + "]"
		}
		return out
	}
	return l.wrapLabel("["+label+"]", st, width-2*l.c.wrapPadding)
}

func hasBreak(s string) bool { return strings.Contains(s, "\n") }

func (l *layout) block(b *Block) {
	bg := &blockGeo{b: b, startx: math.Inf(1), stopx: math.Inf(-1), starty: l.vpos, stopy: math.Inf(-1)}
	if b.Kind == BlockRect {
		bg.fill = b.Fill
	}

	pre := l.c.boxMargin
	post := l.c.boxMargin
	if b.Kind != BlockRect {
		post += l.c.boxTextMargin
	}
	l.bump(pre)
	bg.starty = l.vpos
	if b.Kind != BlockRect {
		bg.title = l.blockTitle(b.Label, l.blockWidth[b])
		if len(bg.title) > 0 {
			_, h := text.MeasureLines(bg.title, styleOf(l.messageStyle()))
			post += math.Max(h, l.c.labelBoxHeight)
		}
	}
	l.bump(post)

	l.stack = append(l.stack, bg)
	l.walk(b.Items)
	l.stack = l.stack[:len(l.stack)-1]

	l.closeBlock(bg)
	if b.Kind == BlockRect {
		l.o.rects = append(l.o.rects, rectOp{
			x: bg.startx, y: bg.starty,
			w: bg.stopx - bg.startx, h: bg.stopy - bg.starty,
			fill: bg.fill,
		})
	}
	l.o.blocks = append(l.o.blocks, bg)
	l.bump(bg.stopy - l.vpos)
}

func (l *layout) closeBlock(bg *blockGeo) {
	if math.IsInf(bg.stopx, -1) || math.IsInf(bg.stopy, -1) {
		// 即使边框是空的，也仍会得到一个可见的（尽管是最小的）方框，
		// 横跨它所夹住的生命线。
		if len(l.parts) > 0 {
			bg.startx = math.Min(bg.startx, l.parts[0].x)
			bg.stopx = math.Max(bg.stopx, l.parts[0].x+l.parts[0].w)
		}
		if math.IsInf(bg.stopx, -1) {
			bg.startx, bg.stopx = 0, l.c.width
		}
		bg.stopy = l.vpos
	}
	if bg.stopy < bg.starty {
		bg.stopy = bg.starty
	}
}

func (l *layout) section(s *Section) {
	if len(l.stack) == 0 {
		return
	}
	bg := l.stack[len(l.stack)-1]
	l.bump(l.c.boxMargin + l.c.boxTextMargin)
	title := l.blockTitle(s.Label, l.blockWidth[bg.b])
	post := l.c.boxMargin
	if len(title) > 0 {
		_, h := text.MeasureLines(title, styleOf(l.messageStyle()))
		post += math.Max(h, l.c.labelBoxHeight)
	}
	bg.sections = append(bg.sections, sectionGeo{y: l.vpos, lines: title})
	l.bump(post)
}

// --- bounds（边界） ---------------------------------------------------------------

func (l *layout) union(x0, y0, x1, y1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	l.bx0 = math.Min(l.bx0, x0)
	l.by0 = math.Min(l.by0, y0)
	l.bx1 = math.Max(l.bx1, x1)
	l.by1 = math.Max(l.by1, y1)
}

// insert 记录图表必须覆盖的一块矩形，并让每个打开的边框按嵌套层数
// 每层各扩大一个 boxMargin，与 bounds.insert 的行为完全一致。
func (l *layout) insert(x0, y0, x1, y1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	l.union(x0, y0, x1, y1)
	for i := len(l.stack) - 1; i >= 0; i-- {
		n := float64(len(l.stack) - i)
		bg := l.stack[i]
		bg.starty = math.Min(bg.starty, y0-n*l.c.boxMargin)
		bg.stopy = math.Max(bg.stopy, y1+n*l.c.boxMargin)
		bg.startx = math.Min(bg.startx, x0-n*l.c.boxMargin)
		bg.stopx = math.Max(bg.stopx, x1+n*l.c.boxMargin)
		l.union(x0-n*l.c.boxMargin, y0-n*l.c.boxMargin, x1+n*l.c.boxMargin, y1+n*l.c.boxMargin)
	}
}

func (l *layout) bump(dy float64) {
	l.vpos += dy
	l.by1 = math.Max(l.by1, l.vpos)
}

// footer 绘制底部镜像的 participant 行，与 mermaid 的做法一致。
func (l *layout) footer() {
	if len(l.parts) == 0 {
		return
	}
	l.bump(l.c.boxMargin * 2)
	maxH := 0.0
	for i := range l.parts {
		g := &l.parts[i]
		g.bottomY = l.vpos
		if !math.IsNaN(g.destroyedY) {
			// 被销毁的 participant 的底部镜像方框会跨越销毁它的那条消息，
			// 与 mermaid 完全一致。
			g.bottomY = g.destroyedY - g.h/2
		}
		maxH = math.Max(maxH, g.h)
	}
	for i := range l.parts {
		g := &l.parts[i]
		l.o.lifelines = append(l.o.lifelines, lineOp{
			x1: g.x + g.w/2, y1: g.lifeTop,
			x2: g.x + g.w/2, y2: g.bottomY,
			color: l.col.lineStroke, width: 1,
		})
		top := g.topY
		start := g.lifeTop
		if !math.IsNaN(g.createdY) {
			top = g.createdY
			start = g.createdY + g.h
			l.o.lifelines[len(l.o.lifelines)-1].y1 = start
		}
		l.o.boxes = append(l.o.boxes, boxOp{x: g.x, y: top, w: g.w, h: g.h, lines: g.lines, actor: g.p.Kind == KindActor})
		l.o.footers = append(l.o.footers, boxOp{x: g.x, y: g.bottomY, w: g.w, h: g.h, lines: g.lines, actor: g.p.Kind == KindActor})
		// actor 的标签挂在小人图形下方，所以要预留它的完整高度。
		bottom := g.bottomY + g.h
		if g.p.Kind == KindActor {
			bottom = g.bottomY + 82
		}
		l.union(g.x, g.bottomY, g.x+g.w, bottom)
	}
	l.bump(maxH + l.c.boxMargin)
}

// --- output（输出） ---------------------------------------------------------------

func (l *layout) svg() string {
	doc := render.NewDoc()
	if len(l.parts) == 0 {
		doc.SetSize(2*l.c.diagramMarginX, 2*l.c.diagramMarginY)
		doc.MinX, doc.MinY = 0, 0
		if l.d != nil && l.d.Title != "" {
			doc.SetSize(2*l.c.diagramMarginX, 2*l.c.diagramMarginY+40)
			doc.MinY = -l.c.diagramMarginY - 40
			doc.Text(l.c.diagramMarginX, -l.c.diagramMarginY-20, l.d.Title, render.TextStyle{
				Family: l.th.FontFamily, Size: 16, Bold: true, Color: l.col.actorText,
			}, "")
		}
		return doc.String()
	}

	w := l.bx1 - l.bx0 + 2*l.c.diagramMarginX
	h := l.by1 - l.by0 + 2*l.c.diagramMarginY
	if l.c.mirrorActors {
		h = h - l.c.boxMargin + l.c.bottomMarginAdj
	}
	titleExtra := 0.0
	if l.d.Title != "" {
		titleExtra = 40
	}
	doc.SetSize(w, h+titleExtra)
	doc.MinX = l.bx0 - l.c.diagramMarginX
	doc.MinY = l.by0 - l.c.diagramMarginY - titleExtra

	if l.d.Title != "" {
		doc.Text((l.bx0+l.bx1)/2, -l.c.diagramMarginY-20, l.d.Title, render.TextStyle{
			Family: l.th.FontFamily, Size: 16, Bold: true, Color: l.col.actorText,
		}, "")
	}

	// 共四层，顺序为：背景、线条、不透明图形、标签。标签永远最后绘制，
	// 并且坐落在自己的不透明底板上，因此生命线或消息线绝不会透过字形；
	// 这正是把绘制拆成几趟的好处：自消息标签居中压在自己的生命线上时
	// 依然可读。
	l.paintBackdrops(doc)
	l.paintLines(doc)
	l.paintShapes(doc)
	l.paintLabels(doc)
	return doc.String()
}

// buildGroups 把 "box ... end" 矩形放到它们的 participant 后面。
func (l *layout) buildGroups() {
	if len(l.parts) == 0 {
		return
	}
	bottom := 0.0
	for i := range l.parts {
		bottom = math.Max(bottom, l.parts[i].bottomY+l.parts[i].h)
	}
	for _, g := range l.d.Groups {
		minX, maxX := math.Inf(1), math.Inf(-1)
		for i := range l.parts {
			if l.parts[i].p.Group != g {
				continue
			}
			minX = math.Min(minX, l.parts[i].x)
			maxX = math.Max(maxX, l.parts[i].x+l.parts[i].w)
		}
		if math.IsInf(minX, 1) {
			continue
		}
		x0, x1 := minX-2*l.c.boxMargin, maxX+2*l.c.boxMargin
		y0, y1 := 0.0, bottom+l.c.boxMargin
		var title []string
		if g.Label != "" {
			title = l.wrapLabel(g.Label, l.actorStyle(), x1-x0-2*l.c.boxTextMargin)
		}
		l.union(x0, y0, x1, y1)
		l.o.groups = append(l.o.groups, groupOp{g: g, x: x0, y: y0, w: x1 - x0, h: y1 - y0, title: title})
	}
}

// paintBackdrops 绘制位于整张图背后的所有内容："box ... end" 分组框
// 和 "rect" 背景色带。
func (l *layout) paintBackdrops(doc *render.Doc) {
	for _, g := range l.o.groups {
		fill := safeColor(g.g.Fill)
		if fill == "" {
			fill = l.col.groupFill
		}
		doc.Rect(g.x, g.y, g.w, g.h, 0, fill, l.col.groupStroke, 1, "")
	}
	for _, r := range l.o.rects {
		doc.Rect(r.x, r.y, r.w, r.h, 0, safeColor(r.fill), "", 0, "")
	}
}

// paintLines 绘制所有描边连接线：生命线、控制结构边框，以及带箭头的
// 消息线。
func (l *layout) paintLines(doc *render.Doc) {
	for _, ln := range l.o.lifelines {
		doc.Polyline([]render.Point{{X: ln.x1, Y: ln.y1}, {X: ln.x2, Y: ln.y2}}, ln.color, ln.width, "")
	}
	for _, bg := range l.o.blocks {
		l.paintBlockFrame(doc, bg)
	}
	for _, m := range l.o.messages {
		l.paintMessageLine(doc, m)
	}
}

// paintShapes 绘制覆盖在线条之上的不透明图形：participant 方框、
// actor 小人、激活条、Note，以及序号气泡。
func (l *layout) paintShapes(doc *render.Doc) {
	for _, b := range l.o.boxes {
		l.paintBoxShape(doc, b)
	}
	for _, a := range l.o.acts {
		doc.Rect(a.x, a.y, a.w, a.h, 0, l.col.activationFill, l.col.activationStroke, 1, "")
	}
	for _, n := range l.o.notes {
		doc.Rect(n.x, n.y, n.w, n.h, 0, l.col.noteFill, l.col.noteStroke, 1, "")
	}
	for _, b := range l.o.footers {
		l.paintBoxShape(doc, b)
	}
	for _, m := range l.o.messages {
		if m.num == "" {
			continue
		}
		x, y := l.numberAnchor(m)
		doc.Circle(x, y, numberRadius, l.col.lineStroke, "", 0, "")
	}
}

// paintLabels 最后绘制所有文字，每个文字都放在不透明底板上，
// 使下方的线条永远不会穿过字形。
func (l *layout) paintLabels(doc *render.Doc) {
	for _, g := range l.o.groups {
		if len(g.title) == 0 {
			continue
		}
		doc.TextLines(g.x+g.w/2, g.y+l.c.boxMargin+l.groupTitleHeight()/2, g.title, render.TextStyle{
			Family: l.th.FontFamily, Size: l.c.actorFontSize, Color: l.col.groupText,
		}, "")
	}
	for _, b := range l.o.boxes {
		l.paintBoxLabel(doc, b)
	}
	for _, bg := range l.o.blocks {
		l.paintBlockLabels(doc, bg)
	}
	for _, n := range l.o.notes {
		doc.TextLines(n.x+n.w/2, n.y+n.h/2, n.lines, l.noteStyle(), "")
	}
	for _, m := range l.o.messages {
		l.paintMessageLabel(doc, m)
	}
	for _, b := range l.o.footers {
		l.paintBoxLabel(doc, b)
	}
}

// numberRadius 是序号气泡的半径。它比 mermaid 的标记略宽一点，
// 这样两位数也仍然能放进圆内。
const numberRadius = 7.0

// numberAnchor 是序号气泡落在消息线上的位置。
func (l *layout) numberAnchor(op msgOp) (float64, float64) {
	g := op.g
	x := g.fromBounds + 1
	switch {
	case math.Abs(g.startx-g.stopx) < 0.001:
		x = g.fromBounds + 1
	case g.startx <= g.stopx:
		x = g.fromBounds + 1
	default:
		x = g.toBounds - 1
	}
	return x, op.lineY
}

func (l *layout) numberSize(num string) float64 {
	switch {
	case len(num) > 5:
		return 7
	case len(num) > 3:
		return 9
	}
	return 12
}

// paintBoxShape 绘制 participant 的不透明主体：圆角方框，或 actor 的
// 小人图形。标签稍后在 paintBoxLabel 中绘制。
func (l *layout) paintBoxShape(doc *render.Doc, b boxOp) {
	if b.actor {
		cx := b.x + b.w/2
		doc.Circle(cx, b.y+10, 15, l.col.actorFill, l.col.actorStroke, 2, "")
		doc.Polyline([]render.Point{{X: cx, Y: b.y + 25}, {X: cx, Y: b.y + 45}}, l.col.actorStroke, 2, "")
		doc.Polyline([]render.Point{{X: cx - 18, Y: b.y + 33}, {X: cx + 18, Y: b.y + 33}}, l.col.actorStroke, 2, "")
		doc.Polyline([]render.Point{{X: cx - 18, Y: b.y + 60}, {X: cx, Y: b.y + 45}}, l.col.actorStroke, 2, "")
		doc.Polyline([]render.Point{{X: cx, Y: b.y + 45}, {X: cx + 16, Y: b.y + 60}}, l.col.actorStroke, 2, "")
		return
	}
	doc.Rect(b.x, b.y, b.w, b.h, 3, l.col.actorFill, l.col.actorStroke, 1, "")
}

// paintBoxLabel 绘制 participant 的名字。它在标签阶段被调用，位于所有
// 线条之后，因此底部镜像与顶部一行始终清晰可读。这里不画底板：名字
// 本身就落在已经是不透明的 participant 方框上（或 actor 小人下方），
// 再加一层背景只会把方框染灰。
func (l *layout) paintBoxLabel(doc *render.Doc, b boxOp) {
	if len(b.lines) == 0 {
		return
	}
	style := l.actorStyle()
	if b.actor {
		doc.TextLines(b.x+b.w/2, b.y+67.5, b.lines, style, "")
		return
	}
	doc.TextLines(b.x+b.w/2, b.y+b.h/2, b.lines, style, "")
}

// 标签底板的内边距：足以让 1.5px 的线条不压到字形。
const (
	labelPadX = 5.0
	labelPadY = 2.5
)

// paintPlate 绘制标签所坐的不透明底板，使生命线、消息线或控制结构的
// 分隔线永远不会透过字形。
func (l *layout) paintPlate(doc *render.Doc, x, y, w, h float64) {
	doc.Rect(x, y, w, h, 2, l.col.labelBg, "", 0, "")
}

// paintBlockFrame 绘制控制结构边框：四条虚线边、各分支之间的虚线
// 分隔，以及切角的关键字框。
func (l *layout) paintBlockFrame(doc *render.Doc, bg *blockGeo) {
	if bg.b.Kind == BlockRect {
		return
	}
	dash := `stroke-dasharray="2,2"`
	doc.Polyline([]render.Point{{X: bg.startx, Y: bg.starty}, {X: bg.stopx, Y: bg.starty}}, l.col.loopStroke, 2, dash)
	doc.Polyline([]render.Point{{X: bg.stopx, Y: bg.starty}, {X: bg.stopx, Y: bg.stopy}}, l.col.loopStroke, 2, dash)
	doc.Polyline([]render.Point{{X: bg.startx, Y: bg.stopy}, {X: bg.stopx, Y: bg.stopy}}, l.col.loopStroke, 2, dash)
	doc.Polyline([]render.Point{{X: bg.startx, Y: bg.starty}, {X: bg.startx, Y: bg.stopy}}, l.col.loopStroke, 2, dash)
	sectionDash := `stroke-dasharray="3,3"`
	for _, s := range bg.sections {
		doc.Polyline([]render.Point{{X: bg.startx, Y: s.y}, {X: bg.stopx, Y: s.y}}, l.col.loopStroke, 2, sectionDash)
	}

	lw, lh := l.c.labelBoxWidth, l.c.labelBoxHeight
	if lw <= 0 {
		lw = 50
	}
	if lh <= 0 {
		lh = 20
	}
	cut := 7.0
	pts := []render.Point{
		{X: bg.startx, Y: bg.starty},
		{X: bg.startx + lw, Y: bg.starty},
		{X: bg.startx + lw, Y: bg.starty + lh - cut},
		{X: bg.startx + lw - cut*1.2, Y: bg.starty + lh},
		{X: bg.startx, Y: bg.starty + lh},
	}
	doc.Polygon(pts, l.col.labelFill, l.col.labelStroke, 1, "")
}

// paintBlockLabels 绘制控制结构的关键字、标题和各分支的标签。关键字
// 按字形度量（而不是字体框）居中到它的切角框上，因此像 "loop" 这样
// 带下行字母的词也不会超出框外。
func (l *layout) paintBlockLabels(doc *render.Doc, bg *blockGeo) {
	if bg.b.Kind == BlockRect {
		return
	}
	lw, lh := l.c.labelBoxWidth, l.c.labelBoxHeight
	if lw <= 0 {
		lw = 50
	}
	if lh <= 0 {
		lh = 20
	}
	labelStyle := render.TextStyle{Family: l.th.FontFamily, Size: l.c.messageFontSize, Color: l.col.labelText}
	size := l.c.messageFontSize
	doc.Text(bg.startx+lw/2, bg.starty+lh/2+size*0.36, bg.b.Kind.Title(), labelStyle, "")

	titleStyle := render.TextStyle{Family: l.th.FontFamily, Size: l.c.messageFontSize, Color: l.col.lineText}
	if len(bg.title) > 0 {
		x := bg.startx + lw/2 + (bg.stopx-bg.startx)/2
		doc.TextLines(x, bg.starty+l.c.boxMargin+l.c.boxTextMargin, bg.title, titleStyle, "")
	}
	for _, s := range bg.sections {
		if len(s.lines) == 0 {
			continue
		}
		x := bg.startx + (bg.stopx-bg.startx)/2
		doc.TextLines(x, s.y+l.c.boxMargin+l.c.boxTextMargin, s.lines, titleStyle, "")
	}
}

// paintMessageLine 绘制一条消息：消息线（或自消息回环）以及它的箭头。
// 标签在标签阶段单独绘制。
func (l *layout) paintMessageLine(doc *render.Doc, op msgOp) {
	g, m := op.g, op.m
	y := op.lineY
	dir := 1.0
	if g.stopx < g.startx {
		dir = -1
	}

	x1, x2 := g.startx, g.stopx
	// 序号气泡压在线上，所以线条从气泡之后开始。
	if op.num != "" {
		if m.Kind == ArrowBidirectional || m.Kind == ArrowBidirectionalDotted {
			if g.startx < g.stopx {
				x1 = g.startx + 12
			} else {
				x1 = g.startx - 6
			}
		} else {
			x1 = g.startx + 6*dir
		}
	}

	extra := ""
	if m.Kind.Dotted() {
		extra = `stroke-dasharray="3,3"`
	}
	if math.Abs(x2-x1) > 0.01 {
		doc.Polyline([]render.Point{{X: x1, Y: y}, {X: x2, Y: y}}, l.col.lineStroke, 1.5, extra)
	} else {
		// 自消息：mermaid 在生命线右侧画出的回环。
		doc.Path(fmt.Sprintf(
			"M %.2f %.2f C %.2f %.2f %.2f %.2f %.2f %.2f",
			x1, y, x1+60, y-10, g.startx+60, y+30, g.startx, y+20),
			"none", l.col.lineStroke, 1.5, extra)
	}

	self := math.Abs(g.startx-g.stopx) < 0.001
	switch {
	case self && m.Kind.HasHead():
		// 回环从右侧折回生命线。
		l.paintHead(doc, m.Kind, g.startx, y+20, -1)
	case !self && m.Kind.HasHead():
		l.paintHead(doc, m.Kind, g.stopx, y, dir)
		if m.Kind == ArrowBidirectional || m.Kind == ArrowBidirectionalDotted {
			l.paintHead(doc, ArrowSolid, g.startx, y, -dir)
		}
	}
}

// paintMessageLabel 绘制消息标签和序号。标签会得到一块不透明底板：
// 自消息居中压在自己的生命线上，如果没有这块底板，虚线生命线就会
// 直接穿过文本。
func (l *layout) paintMessageLabel(doc *render.Doc, op msgOp) {
	g := op.g
	y := op.lineY
	textY := y - 10 - g.textH/2
	cx := (g.startx + g.stopx) / 2
	if len(g.lines) > 0 {
		st := styleOf(l.messageStyle())
		size := l.c.messageFontSize
		lh := text.LineHeight(st)
		n := float64(len(g.lines))
		x0 := cx - g.textW/2
		y0 := textY - (n-1)*lh/2 - size*0.44
		h := (n-1)*lh + size*1.02
		l.paintPlate(doc, x0-labelPadX, y0-labelPadY, g.textW+2*labelPadX, h+2*labelPadY)
		doc.TextLines(cx, textY, g.lines, l.messageStyle(), "")
	}
	if op.num == "" {
		return
	}
	x, ny := l.numberAnchor(op)
	size := l.numberSize(op.num)
	doc.Text(x, ny+size*0.36, op.num, render.TextStyle{
		Family: "sans-serif", Size: size, Color: l.col.numberText, Anchor: "middle",
	}, "")
}

// safeColor 只保留 CSS 颜色所需的字符，因此取自源码的颜色永远
// 不会逃出 fill 属性。
func safeColor(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '#', r == '(', r == ')', r == ',', r == '.', r == '%', r == '-', r == ' ':
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// paintHead 按 mermaid 的箭头标记坐标绘制一个箭头。
func (l *layout) paintHead(doc *render.Doc, kind ArrowKind, x, y, dir float64) {
	switch kind {
	case ArrowSolidCross, ArrowDottedCross:
		doc.Path(fmt.Sprintf(
			"M %.2f %.2f L %.2f %.2f M %.2f %.2f L %.2f %.2f",
			x-4.5*dir, y-3.75, x+3*dir, y+3.75,
			x+3*dir, y-3.75, x-4.5*dir, y+3.75),
			"none", l.col.lineStroke, 1.5, "")
	case ArrowSolidPoint, ArrowDottedPoint:
		doc.Polygon([]render.Point{
			{X: x + 2.5*dir, Y: y},
			{X: x - 6.5*dir, Y: y + 6},
			{X: x - 1.5*dir, Y: y},
			{X: x - 6.5*dir, Y: y - 6},
		}, l.col.lineStroke, "", 0, "")
	case ArrowSolidOpen, ArrowDottedOpen:
		// Mermaid 绘制 "->" 与 "-->" 时不带箭头。
	default:
		doc.Polygon([]render.Point{
			{X: x + 2.1*dir, Y: y},
			{X: x - 7.9*dir, Y: y - 5},
			{X: x - 7.9*dir, Y: y + 5},
		}, l.col.lineStroke, "", 0, "")
	}
}
