package repository

import (
	"database/sql"
	"expense-tracker/internal/models"
	"time"
)

type ExpenseRepository struct {
	db *sql.DB
}

func NewExpenseRepository(db *sql.DB) *ExpenseRepository {
	return &ExpenseRepository{db: db}
}

func (r *ExpenseRepository) CreateUser(email string, passwordHash string) error {
	_, err := r.db.Exec("INSERT INTO users (email, password_hash) VALUES (?, ?)", email, passwordHash)
	return err
}

func (r *ExpenseRepository) GetUserByEmail(email string) (models.User, error) {
	var u models.User
	err := r.db.QueryRow("SELECT id, email, password_hash FROM users WHERE email = ?", email).
		Scan(&u.ID, &u.Email, &u.PasswordHash)
	return u, err
}

func (r *ExpenseRepository) CreateSession(sessionID string, userID int, expiresAt time.Time) error {
	_, err := r.db.Exec(
		"INSERT INTO sessions (session_id, user_id, expires_at) VALUES (?, ?, ?)",
		sessionID, userID, expiresAt.Format(time.RFC3339),
	)
	return err
}

func (r *ExpenseRepository) GetUserIDBySession(sessionID string) (int, error) {
	var userID int
	var expiresStr string

	err := r.db.QueryRow("SELECT user_id, expires_at FROM sessions WHERE session_id = ?", sessionID).
		Scan(&userID, &expiresStr)
	if err != nil {
		return 0, err
	}

	expiresAt, err := time.Parse(time.RFC3339, expiresStr)
	if err != nil || time.Now().After(expiresAt) {
		_ = r.DeleteSession(sessionID)
		return 0, sql.ErrNoRows
	}

	return userID, nil
}

func (r *ExpenseRepository) DeleteSession(sessionID string) error {
	_, err := r.db.Exec("DELETE FROM sessions WHERE session_id = ?", sessionID)
	return err
}

func (r *ExpenseRepository) GetAllCategories() ([]models.Category, error) {
	rows, err := r.db.Query("SELECT id, name FROM categories ORDER BY id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, nil
}

func (r *ExpenseRepository) CategoryExists(categoryID int) (bool, error) {
	var count int
	err := r.db.QueryRow("SELECT COUNT(*) FROM categories WHERE id = ?", categoryID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *ExpenseRepository) GetAll(userID int, categoryID string, dateFrom string, dateTo string) ([]models.Expense, error) {
	query := `
		SELECT e.id, e.user_id, e.amount, e.description, e.date, e.category_id, c.name
		FROM expenses e
		JOIN categories c ON e.category_id = c.id
		WHERE e.user_id = ?
	`
	args := []any{userID}

	if categoryID != "" {
		query += " AND e.category_id = ?"
		args = append(args, categoryID)
	}
	if dateFrom != "" {
		query += " AND e.date >= ?"
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		query += " AND e.date <= ?"
		args = append(args, dateTo)
	}

	query += " ORDER BY e.id DESC"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Expense
	for rows.Next() {
		var e models.Expense
		err := rows.Scan(&e.ID, &e.UserID, &e.Amount, &e.Description, &e.Date, &e.CategoryID, &e.CategoryName)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, nil
}

func (r *ExpenseRepository) Create(userID int, amount float64, desc string, date string, categoryID int) error {
	_, err := r.db.Exec(
		"INSERT INTO expenses (user_id, amount, description, date, category_id) VALUES (?, ?, ?, ?, ?)",
		userID, amount, desc, date, categoryID,
	)
	return err
}

func (r *ExpenseRepository) Delete(id int, userID int) error {
	res, err := r.db.Exec("DELETE FROM expenses WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *ExpenseRepository) GetStatsByCategory(userID int, dateFrom string, dateTo string) ([]models.CategoryStat, error) {
	query := `
		SELECT c.name, SUM(e.amount)
		FROM expenses e
		JOIN categories c ON e.category_id = c.id
		WHERE e.user_id = ?
	`
	args := []any{userID}

	if dateFrom != "" {
		query += " AND e.date >= ?"
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		query += " AND e.date <= ?"
		args = append(args, dateTo)
	}

	query += " GROUP BY c.name ORDER BY SUM(e.amount) DESC"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stats []models.CategoryStat
	for rows.Next() {
		var s models.CategoryStat
		if err := rows.Scan(&s.Category, &s.Total); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	statsList := stats
	return statsList, nil
}

func (r *ExpenseRepository) GetStatsByMonth(userID int, year string) ([]models.MonthStat, error) {
	query := `
		SELECT substr(e.date, 1, 7) AS month, SUM(e.amount)
		FROM expenses e
		WHERE e.user_id = ?
	`
	args := []any{userID}

	if year != "" {
		query += " AND substr(e.date, 1, 4) = ?"
		args = append(args, year)
	}

	query += " GROUP BY month ORDER BY month ASC"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stats []models.MonthStat
	for rows.Next() {
		var s models.MonthStat
		if err := rows.Scan(&s.Month, &s.Total); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	return stats, nil
}
