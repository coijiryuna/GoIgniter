package controllers

import "goigniter/system"

// HomeController embeds BaseController instead of using inheritance.
type HomeController struct {
	system.BaseController
}

func (h *HomeController) Index() {
	data := struct {
		Title   string
		Message string
	}{
		Title:   "Selamat Datang",
		Message: "GoIgniter berhasil dijalankan.",
	}

	if err := h.RenderView("welcome.html", data); err != nil {
		_ = h.JSON(500, map[string]string{"error": err.Error()})
	}
}

func (h *HomeController) Show(id string) {
	_ = h.JSON(200, map[string]string{"id": id})
}
