// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Inventory and reward screens use the shared item catalog. The recruitment
// mileage bar has its own sprite IDs, independent of the awarded item IDs.
func (s *Server) applyItemIcons(icons map[string]string) error {
	if icons == nil {
		return fmt.Errorf("missing item icon map")
	}
	for from, to := range icons {
		for _, name := range []string{strings.TrimPrefix(from, "item:"), to} {
			if name == "" || strings.Trim(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") != "" {
				return fmt.Errorf("invalid item sprite %q", name)
			}
		}
	}
	for _, ref := range []struct{ path, group, list, field string }{
		{"/reference/GetItem", "", "item", "thumbnail_id"},
		{"/reference/GetGacha", "mileage", "list", "res_id"},
	} {
		raw, ok := s.refs[ref.path]
		if !ok {
			continue
		}
		var root Object
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&root); err != nil {
			return err
		}
		group := root
		if ref.group != "" {
			group, _ = root[ref.group].(Object)
		}
		rows, _ := group[ref.list].([]any)
		for _, v := range rows {
			row, _ := v.(Object)
			// Item-specific overrides take priority over shared sprite mappings.
			if ref.list == "item" {
				id, _ := row["id"].(string)
				if icon, found := icons["item:"+id]; found {
					row[ref.field] = icon
					continue
				}
			}
			key, _ := row[ref.field].(string)
			if icon, found := icons[key]; found {
				row[ref.field] = icon
			}
		}
		updated, err := json.Marshal(root)
		if err != nil {
			return err
		}
		s.refs[ref.path] = updated
	}
	return nil
}
