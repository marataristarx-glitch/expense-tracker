package main

import (
	"database/sql"
	"expense-tracker/internal/handlers"
	"expense-tracker/internal/repository"
	"fmt"
	"html/template"
	"net/http"
	"os"

	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"
)

func getEnv(key string, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}

func main() {
	_ = godotenv.Load()

	port := getEnv("PORT", "8080")
	dbPath := getEnv("DB_PATH", "expenses.db")
	secretKey := getEnv("SESSION_SECRET", "default_secret_key")

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		fmt.Printf("Не удалось открыть базу данных: %v\n", err)
		return
	}
	defer db.Close()

	_, err = db.Exec(`
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS sessions (
		session_id TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL,
		expires_at TEXT NOT NULL,
		FOREIGN KEY (user_id) REFERENCES users(id)
	);

	CREATE TABLE IF NOT EXISTS categories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE
	);

	INSERT OR IGNORE INTO categories (name) VALUES 
		('Еда'),
		('Транспорт'),
		('Жильё'),
		('Развлечения'),
		('Прочее');

	CREATE TABLE IF NOT EXISTS expenses (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		amount REAL,
		description TEXT,
		date TEXT,
		category_id INTEGER,
		FOREIGN KEY (user_id) REFERENCES users(id),
		FOREIGN KEY (category_id) REFERENCES categories(id)
	);`)
	if err != nil {
		fmt.Printf("Ошибка при создании таблиц в базе: %v\n", err)
		return
	}

	tpl := template.Must(template.ParseGlob("web/templates/*.html"))

	repo := repository.NewExpenseRepository(db)
	h := handlers.NewExpenseHandler(repo, tpl, secretKey)

	mux := http.NewServeMux()

	fs := http.FileServer(http.Dir("web/static"))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	mux.HandleFunc("/register", h.HandleRegister)
	mux.HandleFunc("/login", h.HandleLogin)
	mux.HandleFunc("/logout", h.HandleLogout)

	mux.HandleFunc("/", h.AuthMiddleware(h.HandleIndex))
	mux.HandleFunc("/delete", h.AuthMiddleware(h.HandleDelete))
	mux.HandleFunc("/export", h.AuthMiddleware(h.HandleExportCSV))
	mux.HandleFunc("/stats", h.AuthMiddleware(h.HandleStatsPage))
	mux.HandleFunc("/api/stats/by-category", h.AuthMiddleware(h.HandleStatsByCategoryAPI))
	mux.HandleFunc("/api/stats/by-month", h.AuthMiddleware(h.HandleStatsByMonthAPI))

	fmt.Println("Сервер Этапа 8 запущен на http://localhost:" + port)

	err = http.ListenAndServe(":"+port, mux)
	if err != nil {
		fmt.Printf("Ошибка при запуске сервера: %v\n", err)
	}
}
