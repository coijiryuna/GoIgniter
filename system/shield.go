package system

// Shield provides role and permission checks like CodeIgniter Shield.
type Shield struct {
	DB *DB
}

func NewShield(db *DB) *Shield {
	return &Shield{DB: db}
}

// HasPermission checks if a user has a specific permission (via groups or direct).
func (s *Shield) HasPermission(userID int, permission string) bool {
	row := s.DB.sql.QueryRow(`
		SELECT COUNT(*) FROM permissions p
		LEFT JOIN group_permissions gp ON gp.permission_id = p.id
		LEFT JOIN user_groups ug ON ug.group_id = gp.group_id AND ug.user_id = ?
		LEFT JOIN user_permissions up ON up.permission_id = p.id AND up.user_id = ?
		WHERE p.name = ? AND (ug.user_id IS NOT NULL OR up.user_id IS NOT NULL)
	`, userID, userID, permission)

	var count int
	if err := row.Scan(&count); err != nil {
		return false
	}
	return count > 0
}

// HasGroup checks if a user belongs to a group.
func (s *Shield) HasGroup(userID int, group string) bool {
	row := s.DB.sql.QueryRow(`
		SELECT COUNT(*) FROM groups g
		JOIN user_groups ug ON ug.group_id = g.id
		WHERE g.name = ? AND ug.user_id = ?
	`, group, userID)

	var count int
	if err := row.Scan(&count); err != nil {
		return false
	}
	return count > 0
}

// AssignGroup assigns a user to a group.
func (s *Shield) AssignGroup(userID, groupID int) error {
	_, err := s.DB.sql.Exec("INSERT IGNORE INTO user_groups (user_id, group_id) VALUES (?, ?)", userID, groupID)
	return err
}

// GrantPermission grants a permission directly to a user.
func (s *Shield) GrantPermission(userID, permissionID int) error {
	_, err := s.DB.sql.Exec("INSERT IGNORE INTO user_permissions (user_id, permission_id) VALUES (?, ?)", userID, permissionID)
	return err
}

// GetUserGroups returns group names for a user.
func (s *Shield) GetUserGroups(userID int) ([]string, error) {
	rows, err := s.DB.sql.Query(`
		SELECT g.name FROM groups g JOIN user_groups ug ON ug.group_id = g.id WHERE ug.user_id = ?
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		groups = append(groups, name)
	}
	return groups, rows.Err()
}
