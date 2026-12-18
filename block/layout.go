package block

import "math"

// blockPosition 复刻上游 layout.ts 的 calculateBlockPosition：
// 把线性序号换算成网格坐标。columns < 0 表示自动列数（所有块排成一行），
// columns == 1 表示单列纵向堆叠。
func blockPosition(columns, position int) (px, py int) {
	if columns <= 0 {
		return position, 0
	}
	if columns == 1 {
		return 0, position
	}
	return position % columns, position / columns
}

// layout 复刻上游 layout.ts 的 layout()：先按子块尺寸自底向上算出每个
// 复合块的尺寸，再自顶向下把子块摆进网格，最后返回所有块的包围盒。
func (d *Diagram) layout() (minX, minY, maxX, maxY float64) {
	padding := d.Config.normalized().Padding
	setBlockSizes(d.Root, 0, 0, padding)
	layoutBlocks(d.Root, padding)
	return findBounds(d.Root)
}

// setBlockSizes 复刻上游 setBlockSizes：复合块的尺寸由子块的最大尺寸与
// 列数决定，子块被拉伸到同一宽度（按 widthInColumns 倍数）与同一高度。
func setBlockSizes(b *Block, siblingW, siblingH, padding float64) {
	if b.W == 0 {
		b.W, b.H = siblingW, siblingH
	}
	if len(b.Children) == 0 {
		return
	}
	for _, c := range b.Children {
		setBlockSizes(c, 0, 0, padding)
	}
	maxW, maxH := maxChildSize(b)
	for _, c := range b.Children {
		wic := float64(c.wic())
		c.W = maxW*wic + padding*(wic-1)
		c.H = maxH
		c.X, c.Y = 0, 0
	}
	for _, c := range b.Children {
		setBlockSizes(c, maxW, maxH, padding)
	}

	columns := b.Columns
	numItems := 0
	for _, c := range b.Children {
		numItems += c.wic()
	}
	xSize := len(b.Children)
	if columns > 0 && columns < numItems {
		xSize = columns
	}
	if xSize <= 0 {
		xSize = 1
	}
	ySize := int(math.Ceil(float64(numItems) / float64(xSize)))
	if ySize <= 0 {
		ySize = 1
	}

	width := float64(xSize)*(maxW+padding) + padding
	height := float64(ySize)*(maxH+padding) + padding + b.headerH
	if width < siblingW {
		width = siblingW
		height = siblingH
		childW := (siblingW - float64(xSize)*padding - padding) / float64(xSize)
		childH := (siblingH - b.headerH - float64(ySize)*padding - padding) / float64(ySize)
		if childH < 0 {
			childH = 0
		}
		for _, c := range b.Children {
			c.W, c.H = childW, childH
			c.X, c.Y = 0, 0
		}
	}
	if width < b.W {
		width = b.W
		num := len(b.Children)
		if columns > 0 && columns < num {
			num = columns
		}
		if num > 0 {
			childW := (width - float64(num)*padding - padding) / float64(num)
			for _, c := range b.Children {
				c.W = childW
			}
		}
	}
	b.W, b.H = width, height
	b.X, b.Y = 0, 0
}

// maxChildSize 复刻上游 getMaxChildSize：取子块归一化宽度（宽度除以
// widthInColumns）与高度的最大值，空格块不参与。
func maxChildSize(b *Block) (maxW, maxH float64) {
	for _, c := range b.Children {
		if c.Shape == ShapeSpace {
			continue
		}
		if nw := c.W / float64(c.wic()); nw > maxW {
			maxW = nw
		}
		if c.H > maxH {
			maxH = c.H
		}
	}
	return maxW, maxH
}

// layoutBlocks 复刻上游 layoutBlocks：按列网格把子块摆进父块，
// 行高取该行子块的最大高度，行与行之间留 padding。
func layoutBlocks(b *Block, padding float64) {
	if len(b.Children) == 0 {
		return
	}
	columns := b.Columns

	// 先算出每一行的最大高度。
	rowHeights := map[int]float64{}
	colPos := 0
	for _, c := range b.Children {
		_, py := blockPosition(columns, colPos)
		if c.H > rowHeights[py] {
			rowHeights[py] = c.H
		}
		filled := c.wic()
		if columns > 0 {
			filled = minInt(filled, columns-colPos%columns)
		}
		colPos += filled
	}

	// 再算出每一行相对父块顶部的偏移。
	rows := make([]int, 0, len(rowHeights))
	for row := range rowHeights {
		rows = append(rows, row)
	}
	sortInts(rows)
	rowYOffsets := make(map[int]float64, len(rows))
	offset := 0.0
	for _, row := range rows {
		rowYOffsets[row] = offset
		offset += rowHeights[row] + padding
	}

	columnPos := 0
	rowPos := 0
	startingPosX := b.X - b.W/2
	for _, c := range b.Children {
		px, py := blockPosition(columns, columnPos)
		_ = px
		if py != rowPos {
			rowPos = py
			startingPosX = b.X - b.W/2
		}
		halfW := c.W / 2
		c.X = startingPosX + padding + halfW
		startingPosX = c.X + halfW

		rowHeight := rowHeights[py]
		if rowHeight <= 0 {
			rowHeight = c.H
		}
		c.Y = b.Y - b.H/2 + b.headerH + rowYOffsets[py] + rowHeight/2 + padding

		layoutBlocks(c, padding)

		filled := c.wic()
		if columns > 0 {
			filled = minInt(filled, columns-columnPos%columns)
		}
		columnPos += filled
	}
}

// findBounds 返回所有块（不含根块）的包围盒。
func findBounds(b *Block) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	var walk func(*Block)
	walk = func(n *Block) {
		if n.ID != "root" && n.W > 0 && n.H > 0 {
			if l := n.X - n.W/2; l < minX {
				minX = l
			}
			if t := n.Y - n.H/2; t < minY {
				minY = t
			}
			if r := n.X + n.W/2; r > maxX {
				maxX = r
			}
			if bt := n.Y + n.H/2; bt > maxY {
				maxY = bt
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(b)
	if math.IsInf(minX, 1) {
		return 0, 0, 0, 0
	}
	return minX, minY, maxX, maxY
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// sortInts 对行号做插入排序（行数很少，避免引入 sort 依赖的额外开销）。
func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
