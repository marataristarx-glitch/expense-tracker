package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"expense-tracker/internal/models"
	"expense-tracker/internal/repository"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type contextKey string

const userIDKey contextKey = "userID"

type ExpenseHandler struct {
	Repo      *repository.ExpenseRepository
	Tpl       *template.Template
	SecretKey string
}

type IndexPageData struct {
	Expenses         []models.Expense
	Categories       []models.Category
	SelectedCategory string
	DateFrom         string
	DateTo           string
	FormError        string
	InputAmount      string
	InputDesc        string
	InputDate        string
	InputCategoryID  int
}

func NewExpenseHandler(repo *repository.ExpenseRepository, tpl *template.Template, secretKey string) *ExpenseHandler {
	return &ExpenseHandler{Repo: repo, Tpl: tpl, SecretKey: secretKey}
}

func (h *ExpenseHandler) generateSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	raw := hex.EncodeToString(b) + h.SecretKey
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (h *ExpenseHandler) AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_id")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		userID, err := h.Repo.GetUserIDBySession(cookie.Value)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		ctx := context.WithValue(r.Context(), userIDKey, userID)
		next(w, r.WithContext(ctx))
	}
}

func (h *ExpenseHandler) HandleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		_ = h.Tpl.ExecuteTemplate(w, "register.html", nil)
		return
	}

	if r.Method == "POST" {
		email := strings.TrimSpace(r.FormValue("email"))
		password := r.FormValue("password")

		if email == "" || !strings.Contains(email, "@") {
			w.WriteHeader(http.StatusBadRequest)
			_ = h.Tpl.ExecuteTemplate(w, "register.html", "Введите корректный email")
			return
		}

		if len(password) < 6 {
			w.WriteHeader(http.StatusBadRequest)
			_ = h.Tpl.ExecuteTemplate(w, "register.html", "Пароль должен быть не короче 6 символов")
			return
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			http.Error(w, "Внутренняя ошибка сервера", http.StatusInternalServerError)
			return
		}

		err = h.Repo.CreateUser(email, string(hash))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = h.Tpl.ExecuteTemplate(w, "register.html", "Пользователь с таким email уже существует")
			return
		}

		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

func (h *ExpenseHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		_ = h.Tpl.ExecuteTemplate(w, "login.html", nil)
		return
	}

	if r.Method == "POST" {
		email := strings.TrimSpace(r.FormValue("email"))
		password := r.FormValue("password")

		if email == "" || password == "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = h.Tpl.ExecuteTemplate(w, "login.html", "Заполните email и пароль")
			return
		}

		user, err := h.Repo.GetUserByEmail(email)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = h.Tpl.ExecuteTemplate(w, "login.html", "Неверный email или пароль")
			return
		}

		err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = h.Tpl.ExecuteTemplate(w, "login.html", "Неверный email или пароль")
			return
		}

		sessionID := h.generateSessionID()
		expiresAt := time.Now().Add(24 * time.Hour)
		if err := h.Repo.CreateSession(sessionID, user.ID, expiresAt); err != nil {
			http.Error(w, "Ошибка создания сессии", http.StatusInternalServerError)
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "session_id",
			Value:    sessionID,
			Expires:  expiresAt,
			Path:     "/",
			HttpOnly: true,
		})

		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func (h *ExpenseHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session_id")
	if err == nil {
		_ = h.Repo.DeleteSession(cookie.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:   "session_id",
		Value:  "",
		MaxAge: -1,
		Path:   "/",
	})

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *ExpenseHandler) HandleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		w.WriteHeader(http.StatusNotFound)
		_ = h.Tpl.ExecuteTemplate(w, "404.html", nil)
		return
	}

	userID := r.Context().Value(userIDKey).(int)

	if r.Method == "GET" {
		categoryID := r.URL.Query().Get("category")
		dateFrom := r.URL.Query().Get("from")
		dateTo := r.URL.Query().Get("to")

		list, err := h.Repo.GetAll(userID, categoryID, dateFrom, dateTo)
		if err != nil {
			http.Error(w, "Ошибка базы данных", http.StatusInternalServerError)
			return
		}

		categories, err := h.Repo.GetAllCategories()
		if err != nil {
			http.Error(w, "Ошибка загрузки категорий", http.StatusInternalServerError)
			return
		}

		data := IndexPageData{
			Expenses:         list,
			Categories:       categories,
			SelectedCategory: categoryID,
			DateFrom:         dateFrom,
			DateTo:           dateTo,
		}

		_ = h.Tpl.ExecuteTemplate(w, "layout.html", data)
		return
	}

	if r.Method == "POST" {
		amountStr := strings.TrimSpace(r.FormValue("amount"))
		desc := strings.TrimSpace(r.FormValue("description"))
		date := strings.TrimSpace(r.FormValue("date"))
		catIDStr := r.FormValue("category_id")

		amount, errAmount := strconv.ParseFloat(amountStr, 64)
		categoryID, errCat := strconv.Atoi(catIDStr)

		var validationErr string
		if errAmount != nil || amount <= 0 {
			validationErr = "Сумма расхода должна быть положительным числом"
		} else if desc == "" {
			validationErr = "Описание расхода не может быть пустым"
		} else if _, err := time.Parse("2006-01-02", date); err != nil {
			validationErr = "Укажите корректную дату"
		} else if errCat != nil {
			validationErr = "Выберите корректную категорию"
		} else {
			exists, err := h.Repo.CategoryExists(categoryID)
			if err != nil {
				http.Error(w, "Ошибка проверки категории", http.StatusInternalServerError)
				return
			}
			if !exists {
				validationErr = "Выбранная категория не существует"
			}
		}

		if validationErr != "" {
			list, _ := h.Repo.GetAll(userID, "", "", "")
			categories, _ := h.Repo.GetAllCategories()

			w.WriteHeader(http.StatusBadRequest)
			data := IndexPageData{
				Expenses:        list,
				Categories:      categories,
				FormError:       validationErr,
				InputAmount:     amountStr,
				InputDesc:       desc,
				InputDate:       date,
				InputCategoryID: categoryID,
			}
			_ = h.Tpl.ExecuteTemplate(w, "layout.html", data)
			return
		}

		if err := h.Repo.Create(userID, amount, desc, date, categoryID); err != nil {
			http.Error(w, "Ошибка при сохранении расхода в базу", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
}

func (h *ExpenseHandler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	userID := r.Context().Value(userIDKey).(int)
	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		http.Error(w, "Некорректный ID записи", http.StatusBadRequest)
		return
	}

	err = h.Repo.Delete(id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Запись не найдена или у вас нет прав на её удаление", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Ошибка базы данных при удалении", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *ExpenseHandler) HandleExportCSV(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(int)
	categoryID := r.URL.Query().Get("category")
	dateFrom := r.URL.Query().Get("from")
	dateTo := r.URL.Query().Get("to")

	list, err := h.Repo.GetAll(userID, categoryID, dateFrom, dateTo)
	if err != nil {
		http.Error(w, "Ошибка выгрузки данных", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\"expenses.csv\"")

	_, _ = w.Write([]byte("\xEF\xBB\xBF"))

	writer := csv.NewWriter(w)
	defer writer.Flush()

	_ = writer.Write([]string{"ID", "Сумма", "Категория", "Описание", "Дата"})

	for _, item := range list {
		row := []string{
			strconv.Itoa(item.ID),
			fmt.Sprintf("%.2f", item.Amount),
			item.CategoryName,
			item.Description,
			item.Date,
		}
		_ = writer.Write(row)
	}
}

func (h *ExpenseHandler) HandleStatsPage(w http.ResponseWriter, r *http.Request) {
	_ = h.Tpl.ExecuteTemplate(w, "stats.html", nil)
}

func (h *ExpenseHandler) HandleStatsByCategoryAPI(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(int)
	dateFrom := r.URL.Query().Get("from")
	dateTo := r.URL.Query().Get("to")

	stats, err := h.Repo.GetStatsByCategory(userID, dateFrom, dateTo)
	if err != nil {
		http.Error(w, "Ошибка расчёта статистики", http.StatusInternalServerError)
		return
	}

	if stats == nil {
		stats = []models.CategoryStat{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(stats)
}

func (h *ExpenseHandler) HandleStatsByMonthAPI(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(int)
	year := r.URL.Query().Get("year")

	stats, err := h.Repo.GetStatsByMonth(userID, year)
	if err != nil {
		http.Error(w, "Ошибка расчёта статистики", http.StatusInternalServerError)
		return
	}

	if stats == nil {
		stats = []models.MonthStat{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(stats)
}
