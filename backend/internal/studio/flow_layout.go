package studio

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	flowNodeWidthDefault  = 168.0
	flowNodeHeightDefault = 56.0
	flowGridSize          = 24.0
	flowColPitch          = 240.0
	flowVerticalGap       = 64.0
	flowOriginX           = 72.0
	flowOriginY           = 40.0
)

type flowPoint struct {
	x float64
	y float64
}

type flowRect struct {
	id     string
	name   string
	x      float64
	y      float64
	width  float64
	height float64
}

type flowSegment struct {
	p1 flowPoint
	p2 flowPoint
}

type parsedFlowNode struct {
	id      string
	name    string
	ntype   string
	x       float64
	y       float64
	flipped bool
	props   map[string]any
}

type parsedFlowEdge struct {
	id   string
	from string
	to   string
	port string
}

func flowNodeWidth(nodeType string) float64 {
	switch nodeType {
	case "start", "end":
		return 124
	case "forEach":
		return 208
	default:
		return flowNodeWidthDefault
	}
}

func flowNodeHeight(nodeType string) float64 {
	switch nodeType {
	case "start", "end":
		return 40
	case "if", "checkRole", "switch":
		return 84
	case "entityAction":
		return 64
	default:
		return flowNodeHeightDefault
	}
}

func flowPortsOf(node parsedFlowNode) []string {
	var ports []string
	switch node.ntype {
	case "if":
		ports = []string{"true", "false"}
	case "checkRole":
		ports = []string{"denied", "granted"}
	case "runLater":
		ports = []string{"scheduled", "exhausted"}
	case "humanApproval":
		ports = []string{"approved", "rejected"}
	case "forEach":
		ports = []string{"each", "done"}
	case "switch":
		raw := strField(node.props, "cases")
		var cases []struct {
			ID string `json:"id"`
		}
		if raw != "" {
			_ = json.Unmarshal([]byte(raw), &cases)
		}
		for _, c := range cases {
			if c.ID != "" {
				ports = append(ports, "case:"+c.ID)
			}
		}
		ports = append(ports, "otherwise")
	case "end", "raiseException", "comment":
		ports = nil
	default:
		ports = []string{"out"}
	}
	if node.flipped && len(ports) > 1 {
		rev := make([]string, len(ports))
		for i := range ports {
			rev[i] = ports[len(ports)-1-i]
		}
		return rev
	}
	return ports
}

func flowNodeRectFromParsed(node parsedFlowNode) flowRect {
	w := flowNodeWidth(node.ntype)
	h := flowNodeHeight(node.ntype)
	name := node.name
	if name == "" {
		name = node.ntype
	}
	return flowRect{
		id:     node.id,
		name:   name,
		x:      node.x + (flowNodeWidthDefault-w)/2,
		y:      node.y,
		width:  w,
		height: h,
	}
}

func flowExitPoint(node parsedFlowNode, port string) flowPoint {
	ports := flowPortsOf(node)
	w := flowNodeWidth(node.ntype)
	idx := -1
	for i, p := range ports {
		if p == port {
			idx = i
			break
		}
	}
	if idx < 0 {
		idx = 0
	}
	at := float64(idx+1) / float64(len(ports)+1)
	return flowPoint{
		x: node.x + (flowNodeWidthDefault-w)/2 + at*w,
		y: node.y + flowNodeHeight(node.ntype),
	}
}

func flowEdgePoints(nodeMap map[string]parsedFlowNode, rects map[string]flowRect, edge parsedFlowEdge) []flowPoint {
	src, ok1 := nodeMap[edge.from]
	dst, ok2 := nodeMap[edge.to]
	if !ok1 || !ok2 {
		return nil
	}
	srcRect := rects[src.id]
	dstRect := rects[dst.id]
	start := flowExitPoint(src, edge.port)
	end := flowPoint{x: dst.x + flowNodeWidthDefault/2, y: dst.y}

	if end.y >= start.y+8 {
		if math.Abs(start.x-end.x) < 1 {
			return []flowPoint{start, end}
		}
		midY := (start.y + end.y) / 2
		return []flowPoint{start, {x: start.x, y: midY}, {x: end.x, y: midY}, end}
	}

	dropY := start.y + 20
	approachY := end.y - 20
	var midX float64
	if dstRect.x > srcRect.x+srcRect.width {
		midX = (srcRect.x + srcRect.width + dstRect.x) / 2
	} else if srcRect.x > dstRect.x+dstRect.width {
		midX = (dstRect.x + dstRect.width + srcRect.x) / 2
	} else {
		midX = math.Max(srcRect.x+srcRect.width, dstRect.x+dstRect.width) + 24
	}
	return []flowPoint{
		start,
		{x: start.x, y: dropY},
		{x: midX, y: dropY},
		{x: midX, y: approachY},
		{x: end.x, y: approachY},
		end,
	}
}

func toFlowSegments(points []flowPoint) []flowSegment {
	var segs []flowSegment
	for i := 0; i < len(points)-1; i++ {
		p1, p2 := points[i], points[i+1]
		if math.Abs(p1.x-p2.x) < 0.5 && math.Abs(p1.y-p2.y) < 0.5 {
			continue
		}
		segs = append(segs, flowSegment{p1: p1, p2: p2})
	}
	return segs
}

func flowSharedTailLength(segs []flowSegment) int {
	if len(segs) >= 3 {
		bus := segs[len(segs)-3]
		if math.Abs(bus.p1.x-bus.p2.x) < 1 && bus.p2.y < bus.p1.y {
			return 3
		}
	}
	return 2
}

func flowSegmentHitsRect(seg flowSegment, rect flowRect) bool {
	const inset = 2.0
	left := rect.x + inset
	right := rect.x + rect.width - inset
	top := rect.y + inset
	bottom := rect.y + rect.height - inset
	if left >= right || top >= bottom {
		return false
	}
	isH := math.Abs(seg.p1.y-seg.p2.y) < 1
	isV := math.Abs(seg.p1.x-seg.p2.x) < 1
	if isH {
		y := seg.p1.y
		if y <= top || y >= bottom {
			return false
		}
		minX := math.Min(seg.p1.x, seg.p2.x)
		maxX := math.Max(seg.p1.x, seg.p2.x)
		return maxX > left && minX < right
	}
	if isV {
		x := seg.p1.x
		if x <= left || x >= right {
			return false
		}
		minY := math.Min(seg.p1.y, seg.p2.y)
		maxY := math.Max(seg.p1.y, seg.p2.y)
		return maxY > top && minY < bottom
	}
	return false
}

func flowSegmentsCrossOrOverlap(s1, s2 flowSegment, allowSharedTargetBus bool) bool {
	if allowSharedTargetBus {
		return false
	}
	h1 := math.Abs(s1.p1.y-s1.p2.y) < 1
	v1 := math.Abs(s1.p1.x-s1.p2.x) < 1
	h2 := math.Abs(s2.p1.y-s2.p2.y) < 1
	v2 := math.Abs(s2.p1.x-s2.p2.x) < 1

	if h1 && v2 {
		hY := s1.p1.y
		hMin, hMax := math.Min(s1.p1.x, s1.p2.x), math.Max(s1.p1.x, s1.p2.x)
		vX := s2.p1.x
		vMin, vMax := math.Min(s2.p1.y, s2.p2.y), math.Max(s2.p1.y, s2.p2.y)
		return vX > hMin+2 && vX < hMax-2 && hY > vMin+2 && hY < vMax-2
	}
	if v1 && h2 {
		vX := s1.p1.x
		vMin, vMax := math.Min(s1.p1.y, s1.p2.y), math.Max(s1.p1.y, s1.p2.y)
		hY := s2.p1.y
		hMin, hMax := math.Min(s2.p1.x, s2.p2.x), math.Max(s2.p1.x, s2.p2.x)
		return vX > hMin+2 && vX < hMax-2 && hY > vMin+2 && hY < vMax-2
	}
	if h1 && h2 {
		if math.Abs(s1.p1.y-s2.p1.y) >= 4 {
			return false
		}
		overlap := math.Min(math.Max(s1.p1.x, s1.p2.x), math.Max(s2.p1.x, s2.p2.x)) -
			math.Max(math.Min(s1.p1.x, s1.p2.x), math.Min(s2.p1.x, s2.p2.x))
		return overlap > 4
	}
	if v1 && v2 {
		if math.Abs(s1.p1.x-s2.p1.x) >= 4 {
			return false
		}
		overlap := math.Min(math.Max(s1.p1.y, s1.p2.y), math.Max(s2.p1.y, s2.p2.y)) -
			math.Max(math.Min(s1.p1.y, s1.p2.y), math.Min(s2.p1.y, s2.p2.y))
		return overlap > 4
	}
	return false
}

func flowFloatField(m map[string]any, key string) float64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	default:
		return 0
	}
}

// validateFlowLayout checks node overlaps, edge-node occlusions, and edge-edge crossings/overlaps in a flow.
func validateFlowLayout(el map[string]any, ptr string) []Diagnostic {
	flowName := strField(el, "name")
	rawNodes := sliceOfMaps(el["nodes"])
	rawEdges := sliceOfMaps(el["edges"])
	if len(rawNodes) == 0 {
		return nil
	}

	nodes := make([]parsedFlowNode, 0, len(rawNodes))
	nodeMap := make(map[string]parsedFlowNode, len(rawNodes))
	rects := make(map[string]flowRect, len(rawNodes))
	hasAnyCoords := false
	for _, n := range rawNodes {
		if _, ok := n["x"]; ok {
			hasAnyCoords = true
		}
		if _, ok := n["y"]; ok {
			hasAnyCoords = true
		}
		x := flowFloatField(n, "x")
		y := flowFloatField(n, "y")
		flipped, _ := n["flipped"].(bool)
		props, _ := n["props"].(map[string]any)
		pn := parsedFlowNode{
			id:      strField(n, "id"),
			name:    strField(n, "name"),
			ntype:   strField(n, "type"),
			x:       x,
			y:       y,
			flipped: flipped,
			props:   props,
		}
		nodes = append(nodes, pn)
		nodeMap[pn.id] = pn
		rects[pn.id] = flowNodeRectFromParsed(pn)
	}
	if !hasAnyCoords {
		return nil
	}

	var diags []Diagnostic
	const hint = "Rearrange node coordinates, use separate End nodes per branch, or omit x/y so Auto-layout places nodes cleanly."

	// 1. Node-node overlaps
	for i := 0; i < len(nodes); i++ {
		a := rects[nodes[i].id]
		for j := i + 1; j < len(nodes); j++ {
			b := rects[nodes[j].id]
			if a.x < b.x+b.width && a.x+a.width > b.x && a.y < b.y+b.height && a.y+a.height > b.y {
				diags = append(diags, Diagnostic{
					Severity: "warning",
					Pointer:  ptr + "/nodes",
					Code:     "flow_node_overlap",
					Detail:   fmt.Sprintf("%s: %q overlaps %q. Move a node or use Auto-layout.", flowName, a.name, b.name),
					Hint:     hint,
				})
			}
		}
	}

	type segEntry struct {
		edge parsedFlowEdge
		src  flowRect
		dst  flowRect
		segs []flowSegment
	}
	var entries []segEntry
	for _, e := range rawEdges {
		pe := parsedFlowEdge{
			id:   strField(e, "id"),
			from: strField(e, "from"),
			to:   strField(e, "to"),
			port: strField(e, "port"),
		}
		src, ok1 := rects[pe.from]
		dst, ok2 := rects[pe.to]
		if !ok1 || !ok2 {
			continue
		}
		pts := flowEdgePoints(nodeMap, rects, pe)
		entries = append(entries, segEntry{edge: pe, src: src, dst: dst, segs: toFlowSegments(pts)})
	}

	// 2. Edge-node occlusions
	for _, entry := range entries {
		if len(entry.segs) == 0 {
			continue
		}
		var blockedBy []string
		for _, node := range nodes {
			rect := rects[node.id]
			hit := false
			for idx, seg := range entry.segs {
				if idx == 0 && rect.id == entry.edge.from {
					continue
				}
				if idx == len(entry.segs)-1 && rect.id == entry.edge.to {
					continue
				}
				if flowSegmentHitsRect(seg, rect) {
					hit = true
					break
				}
			}
			if hit {
				blockedBy = append(blockedBy, rect.name)
			}
		}
		if len(blockedBy) > 0 {
			diags = append(diags, Diagnostic{
				Severity: "warning",
				Pointer:  ptr + "/edges",
				Code:     "flow_edge_occlusion",
				Detail:   fmt.Sprintf("%s: line from %q to %q passes behind %s. Move a node or use Auto-layout.", flowName, entry.src.name, entry.dst.name, strings.Join(blockedBy, ", ")),
				Hint:     hint,
			})
		}
	}

	// 3. Edge-edge crossings / overlaps
	for i := 0; i < len(entries); i++ {
		e1 := entries[i]
		if len(e1.segs) == 0 {
			continue
		}
		for j := i + 1; j < len(entries); j++ {
			e2 := entries[j]
			if len(e2.segs) == 0 {
				continue
			}
			crossed := false
			t1 := flowSharedTailLength(e1.segs)
			t2 := flowSharedTailLength(e2.segs)
			for s1Idx, s1 := range e1.segs {
				for s2Idx, s2 := range e2.segs {
					sharedBus := e1.edge.to == e2.edge.to && s1Idx >= len(e1.segs)-t1 && s2Idx >= len(e2.segs)-t2
					if flowSegmentsCrossOrOverlap(s1, s2, sharedBus) {
						crossed = true
						break
					}
				}
				if crossed {
					break
				}
			}
			if crossed {
				diags = append(diags, Diagnostic{
					Severity: "warning",
					Pointer:  ptr + "/edges",
					Code:     "flow_edge_crossing",
					Detail:   fmt.Sprintf("%s: lines %q and %q cross or overlap. Rearrange nodes or use Auto-layout.", flowName, e1.src.name+" -> "+e1.dst.name, e2.src.name+" -> "+e2.dst.name),
					Hint:     hint,
				})
			}
		}
	}
	return diags
}

func snapToFlowGrid(val float64) float64 {
	return math.Round(val/flowGridSize) * flowGridSize
}

// autoLayoutFlowNodes assigns layered DAG coordinates (x, y) to nodes missing explicit positions.
func autoLayoutFlowNodes(nodes []FlowNodeInput, edges []FlowEdgeInput) []FlowNodeInput {
	out := make([]FlowNodeInput, len(nodes))
	copy(out, nodes)
	if len(out) == 0 {
		return out
	}

	allMissing := true
	for _, n := range out {
		if n.X != 0 || n.Y != 0 {
			allMissing = false
			break
		}
	}
	if !allMissing {
		return out
	}

	nodeIdx := make(map[string]int, len(out))
	parsedMap := make(map[string]parsedFlowNode, len(out))
	outEdges := make(map[string][]FlowEdgeInput, len(out))
	inDeg := make(map[string]int, len(out))
	for i, n := range out {
		nodeIdx[n.ID] = i
		parsedMap[n.ID] = parsedFlowNode{id: n.ID, name: n.Name, ntype: n.Type}
		inDeg[n.ID] = 0
	}
	for _, e := range edges {
		if _, ok1 := nodeIdx[e.From]; ok1 {
			if _, ok2 := nodeIdx[e.To]; ok2 {
				outEdges[e.From] = append(outEdges[e.From], e)
				inDeg[e.To]++
			}
		}
	}

	// Cycle-safe DFS to skip back-edges, then longest-path layering
	dfsState := make(map[string]int, len(out))
	backEdge := make(map[string]bool)
	var dfs func(string)
	dfs = func(id string) {
		dfsState[id] = 1
		for _, e := range outEdges[id] {
			key := e.From + "->" + e.To + ":" + e.Port
			switch dfsState[e.To] {
			case 1:
				backEdge[key] = true
			case 0:
				dfs(e.To)
			}
		}
		dfsState[id] = 2
	}
	for _, n := range out {
		if n.Type == "start" || inDeg[n.ID] == 0 {
			if dfsState[n.ID] == 0 {
				dfs(n.ID)
			}
		}
	}
	for _, n := range out {
		if dfsState[n.ID] == 0 {
			dfs(n.ID)
		}
	}

	fwdOut := make(map[string][]FlowEdgeInput, len(out))
	fwdIn := make(map[string]int, len(out))
	for _, n := range out {
		ports := flowPortsOf(parsedMap[n.ID])
		portPos := make(map[string]int, len(ports))
		for idx, p := range ports {
			portPos[p] = idx
		}
		var list []FlowEdgeInput
		for _, e := range outEdges[n.ID] {
			if !backEdge[e.From+"->"+e.To+":"+e.Port] {
				list = append(list, e)
				fwdIn[e.To]++
			}
		}
		sort.SliceStable(list, func(i, j int) bool {
			return portPos[list[i].Port] < portPos[list[j].Port]
		})
		fwdOut[n.ID] = list
	}

	layer := make(map[string]int, len(out))
	var topo []string
	queue := make([]string, 0, len(out))
	for _, n := range out {
		if fwdIn[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		topo = append(topo, u)
		for _, e := range fwdOut[u] {
			if layer[e.To] < layer[u]+1 {
				layer[e.To] = layer[u] + 1
			}
			fwdIn[e.To]--
			if fwdIn[e.To] == 0 {
				queue = append(queue, e.To)
			}
		}
	}

	layersMap := make(map[int][]string)
	for _, id := range topo {
		l := layer[id]
		layersMap[l] = append(layersMap[l], id)
	}
	sortedLayers := make([]int, 0, len(layersMap))
	for l := range layersMap {
		sortedLayers = append(sortedLayers, l)
	}
	sort.Ints(sortedLayers)

	col := make(map[string]float64, len(out))
	prefs := make(map[string][]float64, len(out))
	for _, l := range sortedLayers {
		ids := layersMap[l]
		for _, id := range ids {
			if _, ok := col[id]; !ok {
				if p := prefs[id]; len(p) > 0 {
					sum := 0.0
					for _, v := range p {
						sum += v
					}
					col[id] = math.Round((sum/float64(len(p)))*2) / 2
				} else {
					col[id] = 0
				}
			}
		}
		sort.SliceStable(ids, func(i, j int) bool { return col[ids[i]] < col[ids[j]] })
		for i := 1; i < len(ids); i++ {
			if col[ids[i]] < col[ids[i-1]]+1 {
				col[ids[i]] = col[ids[i-1]] + 1
			}
		}
		for _, id := range ids {
			outs := fwdOut[id]
			uCol := col[id]
			if len(outs) == 1 {
				prefs[outs[0].To] = append(prefs[outs[0].To], uCol)
			} else if len(outs) == 2 {
				prefs[outs[0].To] = append(prefs[outs[0].To], uCol-1)
				prefs[outs[1].To] = append(prefs[outs[1].To], uCol+1)
			} else if len(outs) >= 3 {
				half := float64(len(outs)-1) / 2
				for idx, e := range outs {
					prefs[e.To] = append(prefs[e.To], uCol-half+float64(idx))
				}
			}
		}
	}

	rowY := make(map[int]float64, len(sortedLayers))
	currY := flowOriginY
	for _, l := range sortedLayers {
		rowY[l] = currY
		maxH := 0.0
		for _, id := range layersMap[l] {
			h := flowNodeHeight(out[nodeIdx[id]].Type)
			if h > maxH {
				maxH = h
			}
		}
		currY = snapToFlowGrid(currY + maxH + flowVerticalGap)
	}

	minX := math.Inf(1)
	for _, n := range out {
		x := col[n.ID] * flowColPitch
		if x < minX {
			minX = x
		}
	}
	shiftX := 0.0
	if !math.IsInf(minX, 1) {
		shiftX = flowOriginX - minX
	}

	for i := range out {
		id := out[i].ID
		out[i].X = snapToFlowGrid(col[id]*flowColPitch + shiftX)
		out[i].Y = snapToFlowGrid(rowY[layer[id]])
	}
	return out
}
