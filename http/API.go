package http

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/riraum/si-cheong/security"
)

func handleJSONError(w http.ResponseWriter, msg string, statusCode int, err error) {
	log.Printf("failed: %s \n code %v \n %s", msg, statusCode, err)

	errorData := struct {
		Message string
		Error   string
	}{
		Message: msg,
		Error:   err.Error(),
	}

	w.WriteHeader(statusCode)
	w.Header().Set("Content-Type", "application/json")

	if err = json.NewEncoder(w).Encode(errorData); err != nil {
		log.Fatalf("failed to encode %v", err)
	}
}

func (s Server) getAPIPosts(w http.ResponseWriter, r *http.Request) {
	par := parseQueryParams(r)

	p, err := s.DB.ReadPosts(par)
	if err != nil {
		handleJSONError(w, "read posts", http.StatusInternalServerError, err)
		return
	}

	for i, post := range p.Posts {
		author, err := s.DB.ReadAuthorByID(post.AuthorID)
		if err != nil {
			handleJSONError(w, "read author name", http.StatusInternalServerError, err)
			return
		}

		p.Posts[i].AuthorName = author.Name
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(http.StatusOK)

	if err = json.NewEncoder(w).Encode(p); err != nil {
		handleJSONError(w, "encode", http.StatusInternalServerError, err)
		return
	}
}

func (s Server) viewAPIPost(w http.ResponseWriter, r *http.Request) {
	p, err := parseGetRValues(r)
	if err != nil {
		handleJSONError(w, "parse values", http.StatusInternalServerError, err)
		return
	}

	p, err = s.DB.ReadPost(int(p.ID))
	if err != nil {
		handleJSONError(w, "read posts", http.StatusNotFound, err)
		return
	}

	p.ParseDate()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err = json.NewEncoder(w).Encode(p); err != nil {
		handleJSONError(w, "execute", http.StatusInternalServerError, err)
		return
	}
}

func (s Server) postAPIPost(w http.ResponseWriter, r *http.Request) {
	author, ok, err := s.authenticated(r)
	if !ok || err != nil {
		handleJSONError(w, "authenticate", http.StatusUnauthorized, err)
		return
	}

	p, err := parsePostRValues(r)
	if err != nil {
		handleJSONError(w, "parse value", http.StatusInternalServerError, err)
		return
	}

	p.AuthorID = author.ID

	if p.Content == "" {
		handleJSONError(w, "post is empty", http.StatusInternalServerError, err)
	}

	if err = s.DB.NewPost(p); err != nil {
		handleJSONError(w, "create new post in db", http.StatusInternalServerError, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err = json.NewEncoder(w).Encode(p); err != nil {
		handleJSONError(w, "encode", http.StatusInternalServerError, err)
		return
	}
}

func (s Server) editAPIPost(w http.ResponseWriter, r *http.Request) {
	p, err := parsePostRValues(r)
	if err != nil {
		handleJSONError(w, "parse values", http.StatusInternalServerError, err)
		return
	}

	existing, err := s.ownedPost(r, int(p.ID))
	if err != nil {
		handleJSONError(w, "edit post", ownerErrorStatus(err), err)
		return
	}

	p.AuthorID = existing.AuthorID // never take the author from the request
	if p.Date == 0 {
		p.Date = existing.Date // keep the old date if none was sent
	}

	if p.Content == "" {
		handleJSONError(w, "post is empty", http.StatusInternalServerError, err)
		return
	}

	if err = s.DB.UpdatePost(p); err != nil {
		handleJSONError(w, "edit post in db", http.StatusInternalServerError, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err = json.NewEncoder(w).Encode(p); err != nil {
		handleJSONError(w, "encode", http.StatusInternalServerError, err)
		return
	}
}

func (s Server) postAPILogin(w http.ResponseWriter, r *http.Request) {
	authorInput := r.FormValue("author")
	passwordInput := r.FormValue("password")

	if passwordInput == "" && authorInput == "" {
		handleJSONError(w, "fields are empty", http.StatusUnauthorized, nil)
		return
	}

	if passwordInput == "" || authorInput == "" {
		handleJSONError(w, "one field is empty", http.StatusUnauthorized, nil)
		return
	}

	// TODO: handle error, adjust to not give away that user doesn't exist
	author, err := s.DB.ReadAuthorByName(authorInput)
	if err != nil || security.CheckPasswordHash([]byte(author.Password), []byte(passwordInput)) != nil {
		s.handleHTMLError(w, "user password combination not correct", http.StatusUnauthorized, err)
		return
	}

	hashed := fmt.Sprintf("%s:%s", author.Name, author.Password)

	encryptedValue, err := security.Encrypt([]byte(hashed), s.Key)
	if err != nil {
		handleJSONError(w, "encrypt error", http.StatusInternalServerError, err)
		return
	}

	c := http.Cookie{
		Name:     "authorName",
		Value:    base64.StdEncoding.EncodeToString(encryptedValue),
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}

	http.SetCookie(w, &c)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err = json.NewEncoder(w).Encode("logged in"); err != nil {
		log.Printf("failed to encode login response: %v", err)
	}
}

func (s Server) getAPILogout(w http.ResponseWriter, _ *http.Request) {
	c := http.Cookie{
		Name:     "authorName",
		MaxAge:   0,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}

	http.SetCookie(w, &c)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode("logged out"); err != nil {
		handleJSONError(w, "encode", http.StatusInternalServerError, err)
	}
}
