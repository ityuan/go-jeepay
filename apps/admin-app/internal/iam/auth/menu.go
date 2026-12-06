package auth

import "sort"

// BuildMenuTree 按原 Jeepay 的 entId、pid、children、entSort 规则组装菜单树。
func BuildMenuTree(menus []Menu) []*Menu {
	if len(menus) == 0 {
		return []*Menu{}
	}
	nodes := make(map[string]*Menu, len(menus))
	for _, menu := range menus {
		item := menu
		item.Children = nil
		nodes[item.EntID] = &item
	}

	roots := make([]*Menu, 0)
	for _, menu := range menus {
		node := nodes[menu.EntID]
		parent, exists := nodes[menu.PID]
		if exists && menu.PID != menu.EntID {
			parent.Children = append(parent.Children, node)
		} else {
			roots = append(roots, node)
		}
	}
	sortMenuTree(roots)
	return roots
}

func sortMenuTree(items []*Menu) {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].EntSort < items[j].EntSort
	})
	for _, item := range items {
		sortMenuTree(item.Children)
	}
}
