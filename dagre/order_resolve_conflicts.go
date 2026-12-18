package dagre

import "github.com/xmengnet/go-mermaid/graph"

// 移植自 src/dagre/order/resolve-conflicts.js。

// resolveConflicts 把约束图强制要求处于同一块的条目合并，
// 并按约束顺序返回剩余条目。
func resolveConflicts(entries []*barycenterEntry, cg *graph.Graph) []*sortEntry {
	mappedEntries := make(map[string]*sortEntry, len(entries))
	var order []string
	for i, entry := range entries {
		tmp := &sortEntry{
			indegree: 0,
			in:       nil,
			out:      nil,
			vs:       []string{entry.v},
			i:        i,
		}
		if entry.hasBarycenter {
			tmp.barycenter = entry.barycenter
			tmp.hasBarycenter = true
			tmp.weight = entry.weight
		}
		mappedEntries[entry.v] = tmp
		order = append(order, entry.v)
	}

	for _, e := range cg.Edges() {
		entryV, okV := mappedEntries[e.V]
		entryW, okW := mappedEntries[e.W]
		if okV && okW {
			entryW.indegree++
			entryV.out = append(entryV.out, entryW)
		}
	}

	// 对映射后的 entries 对象做 _.filter：按 JavaScript 属性顺序。
	var sourceSet []*sortEntry
	for _, key := range jsKeyOrder(order) {
		if entry := mappedEntries[key]; entry.indegree == 0 {
			sourceSet = append(sourceSet, entry)
		}
	}
	return doResolveConflicts(sourceSet)
}

func doResolveConflicts(sourceSet []*sortEntry) []*sortEntry {
	var entries []*sortEntry
	for len(sourceSet) > 0 {
		entry := sourceSet[len(sourceSet)-1]
		sourceSet = sourceSet[:len(sourceSet)-1]
		entries = append(entries, entry)

		// handleIn，作用于反转后的 in 列表（上游原地反转）。
		for i := len(entry.in) - 1; i >= 0; i-- {
			uEntry := entry.in[i]
			if uEntry.merged {
				continue
			}
			if !uEntry.hasBarycenter || !entry.hasBarycenter || uEntry.barycenter >= entry.barycenter {
				mergeEntries(entry, uEntry)
			}
		}
		// handleOut（处理出边）
		for _, wEntry := range entry.out {
			wEntry.in = append(wEntry.in, entry)
			wEntry.indegree--
			if wEntry.indegree == 0 {
				sourceSet = append(sourceSet, wEntry)
			}
		}
	}

	out := make([]*sortEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.merged {
			continue
		}
		// _.pick(entry, ['vs', 'i', 'barycenter', 'weight'])
		out = append(out, &sortEntry{
			vs:            entry.vs,
			i:             entry.i,
			barycenter:    entry.barycenter,
			hasBarycenter: entry.hasBarycenter,
			weight:        entry.weight,
		})
	}
	return out
}

func mergeEntries(target, source *sortEntry) {
	sum := 0.0
	weight := 0.0
	if truthyNumber(target.weight) {
		sum += target.barycenter * target.weight
		weight += target.weight
	}
	if truthyNumber(source.weight) {
		sum += source.barycenter * source.weight
		weight += source.weight
	}
	// source.vs.concat(target.vs)
	target.vs = append(append([]string{}, source.vs...), target.vs...)
	// 上游无条件赋值：0/0 会变成 NaN，之后表现为
	// 「没有真正的重心」，但该属性依然存在。
	target.barycenter = sum / weight
	target.hasBarycenter = true
	target.weight = weight
	if source.i < target.i {
		target.i = source.i
	}
	source.merged = true
}
