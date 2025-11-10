package mst

import (
	"slices"
	"sync/atomic"
)

const delta = 10

type Edge struct {
	a    int32
	b    int32
	cost int
}

type Graph = []Edge

func GetMST(graph Graph, n int) Graph {
	dsu := NewDSU(n)

	// Параллельная сортировка рёбер по весу
	slices.SortFunc(graph, func(a, b Edge) int {
		return a.cost - b.cost
	})

	mst := make([]Edge, 0, n-1)
	queue := graph

	for len(queue) > 0 {
		end := min(len(queue), delta)
		block := queue[:end]
		queue = queue[end:]

		// Параллельный reserve для всех рёбер в блоке
		reserved := make([]bool, len(block))
		// Тут параллельный фор: parallel for i in block: reserved[i] = dsu.Reserve(block[i])
		for i := range block {
			reserved[i] = dsu.Reserve(block[i])
		}

		// Параллельно ищем первого подходящее ребро
		var firstIndex int32 = -1
		// parallel for с atomic CAS для установки firstIndex
		for i := range reserved {
			if reserved[i] {
				// Атомарно захватываем первое подходящее ребро
				if atomic.CompareAndSwapInt32(&firstIndex, -1, int32(i)) {
					if dsu.Commit(block[i]) {
						mst = append(mst, block[i])
					}
				}
			}
		}

		if firstIndex == -1 {
			continue // Нет подходящих рёбер (все взяли)
		}

		// Собираем зарезервированные рёбра (кроме закоммиченного) для следующей итерации
		reservedEdges := make([]Edge, 0, len(block))
		for i, edge := range block {
			if reserved[i] && int32(i) != firstIndex {
				reservedEdges = append(reservedEdges, edge)
			}
		}

		// Добавляем не взятые ребра в начало очереди
		queue = append(reservedEdges, queue...)
	}

	return mst
}

type DSU struct {
	parent []atomic.Int32
	rank   []int32
}

func NewDSU(n int) *DSU {
	parent := make([]atomic.Int32, n)
	for i := range parent {
		parent[i].Store(int32(i))
	}
	return &DSU{
		parent: parent,
		rank:   make([]int32, n),
	}
}

func (d *DSU) Find(v int32) int32 {
	// Path compression с атомарными операциями
	for {
		u := d.parent[v].Load()
		if u == v {
			return v
		}
		w := d.parent[u].Load()
		if u == w {
			return u
		}
		// Сжатие пути (может не сработать)
		if d.parent[v].CompareAndSwap(u, w) {
			v = w
		} else {
			v = d.parent[v].Load()
		}
	}
}

func (d *DSU) Reserve(e Edge) bool {
	u := d.Find(e.a)
	v := d.Find(e.b)

	if u == v {
		return false
	}

	if u > v {
		u, v = v, u
	}

	// Пытаемся зарезервировать слияние
	return d.parent[v].CompareAndSwap(v, u)
}

func (d *DSU) Commit(e Edge) bool {
	u := d.Find(e.a)
	v := d.Find(e.b)

	if u == v {
		return false
	}

	if d.rank[u] < d.rank[v] {
		u, v = v, u
	} else if d.rank[u] == d.rank[v] {
		d.rank[u]++
	}

	// Фиксируем слияние
	d.parent[v].Store(u)
	return true
}
