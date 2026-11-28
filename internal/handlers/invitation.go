package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"sukamoto/internal/middleware"
	"sukamoto/internal/repository"
	"sukamoto/internal/services"
)

type inviteListPage struct {
	Title       string
	User        *repository.User
	Invitations []inviteView
}

type inviteView struct {
	ID           int64
	Slug         string
	Status       string
	StatusLabel  string
	TemplateName string
	Couple       string
	PublicURL    string
	CanEdit      bool
}

type inviteEditPage struct {
	Title      string
	User       *repository.User
	Invitation *repository.Invitation
	Basic      map[string]string
	Events     []repository.InvitationEvent
	Error      string
	Success    string
}

type publicInvitePage struct {
	Invitation *repository.Invitation
	Basic      map[string]string
	Events     []repository.InvitationEvent
	Photos     []repository.InvitationPhoto
	Expired    bool
	NotActive  bool
}

func (h *Handler) MyInvitations(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	list, err := h.Repo.InvitationByUser(u.ID)
	if err != nil {
		log.Printf("invitations: %v", err)
		http.Error(w, "Gagal memuat undangan", http.StatusInternalServerError)
		return
	}
	views := make([]inviteView, 0, len(list))
	for _, inv := range list {
		couple := strings.TrimSpace(inv.GroomName + " & " + inv.BrideName)
		if couple == " & " || couple == "" {
			couple = "(Belum diisi)"
		}
		views = append(views, inviteView{
			ID:           inv.ID,
			Slug:         inv.Slug,
			Status:       inv.Status,
			StatusLabel:  inviteStatusLabel(inv.Status),
			TemplateName: inv.TemplateName,
			Couple:       couple,
			PublicURL:    "/undangan/" + inv.Slug,
			CanEdit:      inv.Status == "draft" || inv.Status == "active",
		})
	}
	h.render(w, http.StatusOK, "invitations.html", inviteListPage{
		Title: "Undangan Saya", User: u, Invitations: views,
	})
}

func (h *Handler) InvitationEdit(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "ID tidak valid", http.StatusBadRequest)
		return
	}
	inv, err := h.Repo.InvitationByID(id)
	if err != nil || inv.UserID != u.ID {
		http.NotFound(w, r)
		return
	}
	basic := map[string]string{}
	if raw, err := h.Repo.ModuleJSON(id, "basic_info"); err == nil {
		_ = json.Unmarshal([]byte(raw), &basic)
	}
	events, _ := h.Repo.EventsByInvitation(id)
	h.render(w, http.StatusOK, "invitation_edit.html", inviteEditPage{
		Title: "Edit Undangan", User: u, Invitation: inv, Basic: basic, Events: events,
	})
}

func (h *Handler) InvitationSave(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	id, err := strconv.ParseInt(r.PostFormValue("invitation_id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "ID tidak valid", http.StatusBadRequest)
		return
	}
	inv, err := h.Repo.InvitationByID(id)
	if err != nil || inv.UserID != u.ID {
		http.NotFound(w, r)
		return
	}

	basic := map[string]string{
		"groom_name":      strings.TrimSpace(r.PostFormValue("groom_name")),
		"bride_name":      strings.TrimSpace(r.PostFormValue("bride_name")),
		"groom_parents":   strings.TrimSpace(r.PostFormValue("groom_parents")),
		"bride_parents":   strings.TrimSpace(r.PostFormValue("bride_parents")),
		"opening_message": strings.TrimSpace(r.PostFormValue("opening_message")),
		"story":           strings.TrimSpace(r.PostFormValue("story")),
	}
	raw, _ := json.Marshal(basic)
	if err := h.Repo.UpsertModule(id, "basic_info", string(raw), basic["groom_name"] != "" && basic["bride_name"] != ""); err != nil {
		log.Printf("save basic: %v", err)
		http.Error(w, "Gagal menyimpan", http.StatusInternalServerError)
		return
	}

	// Up to 2 events for Silver
	var events []repository.InvitationEvent
	for i := 1; i <= 2; i++ {
		prefix := "event" + strconv.Itoa(i) + "_"
		name := strings.TrimSpace(r.PostFormValue(prefix + "name"))
		if name == "" {
			continue
		}
		events = append(events, repository.InvitationEvent{
			EventName: name,
			EventDate: strings.TrimSpace(r.PostFormValue(prefix + "date")),
			StartTime: strings.TrimSpace(r.PostFormValue(prefix + "start")),
			EndTime:   strings.TrimSpace(r.PostFormValue(prefix + "end")),
			Timezone:  "WIB",
			VenueName: strings.TrimSpace(r.PostFormValue(prefix + "venue")),
			Address:   strings.TrimSpace(r.PostFormValue(prefix + "address")),
			MapsURL:   strings.TrimSpace(r.PostFormValue(prefix + "maps")),
		})
	}
	if err := h.Repo.ReplaceEvents(id, events); err != nil {
		log.Printf("save events: %v", err)
	}

	if r.PostFormValue("publish") == "1" && inv.Status == "draft" {
		if basic["groom_name"] == "" || basic["bride_name"] == "" {
			http.Redirect(w, r, "/invitation/edit?id="+strconv.FormatInt(id, 10)+"&err=nama", http.StatusSeeOther)
			return
		}
		if err := h.Repo.ActivateInvitation(id); err != nil {
			log.Printf("activate: %v", err)
		}
	}

	http.Redirect(w, r, "/invitation/edit?id="+strconv.FormatInt(id, 10)+"&ok=1", http.StatusSeeOther)
}

func (h *Handler) InvitationGallery(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	r.Body = http.MaxBytesReader(w, r.Body, h.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(h.MaxUploadBytes + 1<<20); err != nil {
		http.Error(w, "form terlalu besar", http.StatusRequestEntityTooLarge)
		return
	}
	id, err := strconv.ParseInt(r.FormValue("invitation_id"), 10, 64)
	if err != nil {
		http.Error(w, "ID tidak valid", http.StatusBadRequest)
		return
	}
	inv, err := h.Repo.InvitationByID(id)
	if err != nil || inv.UserID != u.ID {
		http.NotFound(w, r)
		return
	}
	count, _ := h.Repo.CountPhotos(id)
	if count >= 10 {
		http.Redirect(w, r, "/invitation/edit?id="+strconv.FormatInt(id, 10)+"&err=gallery", http.StatusSeeOther)
		return
	}
	file, hdr, err := r.FormFile("photo")
	if err != nil {
		http.Redirect(w, r, "/invitation/edit?id="+strconv.FormatInt(id, 10)+"&err=photo", http.StatusSeeOther)
		return
	}
	defer file.Close()
	rel, err := services.SaveUpload(file, hdr, h.UploadDir, "gallery", h.MaxUploadBytes)
	if err != nil {
		log.Printf("gallery upload: %v", err)
		http.Redirect(w, r, "/invitation/edit?id="+strconv.FormatInt(id, 10)+"&err=upload", http.StatusSeeOther)
		return
	}
	_ = h.Repo.AddPhoto(id, "gallery", rel, "", count)
	http.Redirect(w, r, "/invitation/edit?id="+strconv.FormatInt(id, 10)+"&ok=photo", http.StatusSeeOther)
}

func (h *Handler) PublicInvitation(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, "/undangan/")
	slug = strings.Trim(slug, "/")
	if slug == "" || strings.Contains(slug, "/") {
		http.NotFound(w, r)
		return
	}
	inv, err := h.Repo.InvitationBySlug(slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	page := publicInvitePage{Invitation: inv}
	if inv.Status != "active" {
		page.NotActive = true
		h.render(w, http.StatusOK, "undangan_public.html", page)
		return
	}
	basic := map[string]string{}
	if raw, err := h.Repo.ModuleJSON(inv.ID, "basic_info"); err == nil {
		_ = json.Unmarshal([]byte(raw), &basic)
	}
	events, _ := h.Repo.EventsByInvitation(inv.ID)
	photos, _ := h.Repo.PhotosByInvitation(inv.ID)
	page.Basic = basic
	page.Events = events
	page.Photos = photos
	h.render(w, http.StatusOK, "undangan_public.html", page)
}

func inviteStatusLabel(s string) string {
	switch s {
	case "draft":
		return "Draft — lengkapi data lalu publikasikan"
	case "active":
		return "Aktif"
	case "expired":
		return "Kedaluwarsa"
	case "disabled":
		return "Dinonaktifkan"
	default:
		return s
	}
}
