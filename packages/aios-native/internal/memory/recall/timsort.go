package recall

func sortMemo(rows []scoredEvent, compare func(scoredEvent, scoredEvent) int) {
	// Natural runs and binary insertion reproduce V8's initial TimSort phase.
	// Longer arrays are merged using the same stable run stack (see below).
	if len(rows) < 2 {
		return
	}
	minRun, r := len(rows), 0
	for minRun >= 64 {
		r |= minRun & 1
		minRun >>= 1
	}
	minRun += r
	type run struct{ start, length int }
	stack := []run{}
	merger := timMerge{rows: rows, compare: compare, minGallop: 7}
	merge := func(index int) {
		a, b := stack[index], stack[index+1]
		merger.merge(a.start, a.length, b.start, b.length)
		stack[index].length += b.length
		stack = append(stack[:index+1], stack[index+2:]...)
	}
	for start := 0; start < len(rows); {
		end := start + 1
		if end < len(rows) {
			descending := compare(rows[end], rows[start]) < 0
			end++
			for end < len(rows) {
				c := compare(rows[end], rows[end-1])
				if descending && c >= 0 || !descending && c < 0 {
					break
				}
				end++
			}
			if descending {
				for i, j := start, end-1; i < j; i, j = i+1, j-1 {
					rows[i], rows[j] = rows[j], rows[i]
				}
			}
		}
		force := start + minRun
		if force > len(rows) {
			force = len(rows)
		}
		if end < force {
			for next := end; next < force; next++ {
				pivot := rows[next]
				low, high := start, next
				for low < high {
					mid := (low + high) / 2
					if compare(pivot, rows[mid]) < 0 {
						high = mid
					} else {
						low = mid + 1
					}
				}
				copy(rows[low+1:next+1], rows[low:next])
				rows[low] = pivot
			}
			end = force
		}
		stack = append(stack, run{start, end - start})
		start = end
		for len(stack) > 1 {
			n := len(stack) - 2
			if n > 0 && stack[n-1].length <= stack[n].length+stack[n+1].length || n > 1 && stack[n-2].length <= stack[n-1].length+stack[n].length {
				if stack[n-1].length < stack[n+1].length {
					n--
				}
			} else if stack[n].length > stack[n+1].length {
				break
			}
			merge(n)
		}
	}
	for len(stack) > 1 {
		n := len(stack) - 2
		if n > 0 && stack[n-1].length < stack[n+1].length {
			n--
		}
		merge(n)
	}
}

// V8 TimSort's galloping/merge direction is observable because the canonical
// epsilon comparator is non-transitive. A generic stable sort changes winners.
// Algorithm reference: Node v24.16.0 deps/v8/third_party/v8/builtins/array-sort.tq.
type timMerge struct {
	rows      []scoredEvent
	compare   func(scoredEvent, scoredEvent) int
	minGallop int
}

func (m *timMerge) gallop(a []scoredEvent, key scoredEvent, base, n, hint int, right bool) int {
	less := func(value scoredEvent) bool {
		if right {
			return m.compare(key, value) >= 0
		}
		return m.compare(value, key) < 0
	}
	last, offset := 0, 1
	if less(a[base+hint]) {
		maximum := n - hint
		for offset < maximum && less(a[base+hint+offset]) {
			last = offset
			offset = offset*2 + 1
		}
		if offset > maximum {
			offset = maximum
		}
		last += hint
		offset += hint
	} else {
		maximum := hint + 1
		for offset < maximum && !less(a[base+hint-offset]) {
			last = offset
			offset = offset*2 + 1
		}
		if offset > maximum {
			offset = maximum
		}
		last, offset = hint-offset, hint-last
	}
	last++
	for last < offset {
		mid := last + (offset-last)/2
		if less(a[base+mid]) {
			last = mid + 1
		} else {
			offset = mid
		}
	}
	return offset
}

func (m *timMerge) merge(a, na, b, nb int) {
	k := m.gallop(m.rows, m.rows[b], a, na, 0, true)
	a += k
	na -= k
	if na == 0 {
		return
	}
	nb = m.gallop(m.rows, m.rows[a+na-1], b, nb, nb-1, false)
	if nb == 0 {
		return
	}
	if na <= nb {
		m.low(a, na, b, nb)
	} else {
		m.high(a, na, b, nb)
	}
}

func (m *timMerge) low(a, na, b, nb int) {
	temp := append([]scoredEvent{}, m.rows[a:a+na]...)
	dest, ca, cb := a, 0, b
	m.rows[dest] = m.rows[cb]
	dest++
	cb++
	nb--
	minGallop := m.minGallop
	for nb > 0 && na > 1 {
		winsA, winsB := 0, 0
		for nb > 0 && na > 1 {
			if m.compare(m.rows[cb], temp[ca]) < 0 {
				m.rows[dest] = m.rows[cb]
				dest++
				cb++
				nb--
				winsB++
				winsA = 0
			} else {
				m.rows[dest] = temp[ca]
				dest++
				ca++
				na--
				winsA++
				winsB = 0
			}
			if winsA >= minGallop || winsB >= minGallop {
				break
			}
		}
		if nb == 0 || na <= 1 {
			break
		}
		minGallop++
		first := true
		for winsA >= 7 || winsB >= 7 || first {
			first = false
			minGallop--
			if minGallop < 1 {
				minGallop = 1
			}
			m.minGallop = minGallop
			winsA = m.gallop(temp, m.rows[cb], ca, na, 0, true)
			copy(m.rows[dest:dest+winsA], temp[ca:ca+winsA])
			dest += winsA
			ca += winsA
			na -= winsA
			if na <= 1 {
				break
			}
			m.rows[dest] = m.rows[cb]
			dest++
			cb++
			nb--
			if nb == 0 {
				break
			}
			winsB = m.gallop(m.rows, temp[ca], cb, nb, 0, false)
			copy(m.rows[dest:dest+winsB], m.rows[cb:cb+winsB])
			dest += winsB
			cb += winsB
			nb -= winsB
			if nb == 0 {
				break
			}
			m.rows[dest] = temp[ca]
			dest++
			ca++
			na--
			if na <= 1 {
				break
			}
		}
		if nb == 0 || na <= 1 {
			break
		}
		minGallop++
		m.minGallop = minGallop
	}
	if na == 1 && nb > 0 {
		copy(m.rows[dest:dest+nb], m.rows[cb:cb+nb])
		m.rows[dest+nb] = temp[ca]
	} else if na > 0 {
		copy(m.rows[dest:dest+na], temp[ca:ca+na])
	}
}

func (m *timMerge) high(a, na, b, nb int) {
	temp := append([]scoredEvent{}, m.rows[b:b+nb]...)
	dest, ca, cb := b+nb-1, a+na-1, nb-1
	m.rows[dest] = m.rows[ca]
	dest--
	ca--
	na--
	minGallop := m.minGallop
	for na > 0 && nb > 1 {
		winsA, winsB := 0, 0
		for na > 0 && nb > 1 {
			if m.compare(temp[cb], m.rows[ca]) < 0 {
				m.rows[dest] = m.rows[ca]
				dest--
				ca--
				na--
				winsA++
				winsB = 0
			} else {
				m.rows[dest] = temp[cb]
				dest--
				cb--
				nb--
				winsB++
				winsA = 0
			}
			if winsA >= minGallop || winsB >= minGallop {
				break
			}
		}
		if na == 0 || nb <= 1 {
			break
		}
		minGallop++
		first := true
		for winsA >= 7 || winsB >= 7 || first {
			first = false
			minGallop--
			if minGallop < 1 {
				minGallop = 1
			}
			m.minGallop = minGallop
			winsA = na - m.gallop(m.rows, temp[cb], a, na, na-1, true)
			copy(m.rows[dest-winsA+1:dest+1], m.rows[ca-winsA+1:ca+1])
			dest -= winsA
			ca -= winsA
			na -= winsA
			if na == 0 {
				break
			}
			m.rows[dest] = temp[cb]
			dest--
			cb--
			nb--
			if nb <= 1 {
				break
			}
			winsB = nb - m.gallop(temp, m.rows[ca], 0, nb, nb-1, false)
			copy(m.rows[dest-winsB+1:dest+1], temp[cb-winsB+1:cb+1])
			dest -= winsB
			cb -= winsB
			nb -= winsB
			if nb <= 1 {
				break
			}
			m.rows[dest] = m.rows[ca]
			dest--
			ca--
			na--
			if na == 0 {
				break
			}
		}
		if na == 0 || nb <= 1 {
			break
		}
		minGallop++
		m.minGallop = minGallop
	}
	if nb == 1 && na > 0 {
		copy(m.rows[dest-na+1:dest+1], m.rows[ca-na+1:ca+1])
		m.rows[dest-na] = temp[cb]
	} else if nb > 0 {
		copy(m.rows[dest-nb+1:dest+1], temp[:nb])
	}
}
