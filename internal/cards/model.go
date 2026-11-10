package cards

import "time"

const (
	TypeRole  = "role"
	TypeItem  = "item"
	TypeScene = "scene"

	StepTheme = 1
	StepSet   = 2
	StepCard  = 3
)

type Theme struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Faction     string    `json:"faction"`
	Description string    `json:"description"`
	CoverURL    string    `json:"coverUrl"`
	Color       string    `json:"color"`
	Tags        []string  `json:"tags"`
	Prompt      string    `json:"prompt"`
	Version     int       `json:"version"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type ThemeVersion struct {
	ID        string    `json:"id"`
	ThemeID   string    `json:"themeId"`
	Version   int       `json:"version"`
	Snapshot  Theme     `json:"snapshot"`
	CreatedAt time.Time `json:"createdAt"`
}

type Set struct {
	ID          string    `json:"id"`
	WorkID      string    `json:"workId"`
	OwnerID     string    `json:"ownerId"`
	ThemeID     string    `json:"themeId"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Mode        string    `json:"mode"`
	CardCount   int       `json:"cardCount"`
	Step        int       `json:"step"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Card struct {
	ID               string    `json:"id"`
	SetID            string    `json:"setId"`
	OwnerID          string    `json:"ownerId"`
	Index            int       `json:"index"`
	Type             string    `json:"type"`
	Name             string    `json:"name"`
	Title            string    `json:"title"`
	Rarity           string    `json:"rarity"`
	Role             string    `json:"role"`
	Cost             int       `json:"cost"`
	Attack           int       `json:"attack"`
	Health           int       `json:"health"`
	Element          string    `json:"element"`
	SkillName        string    `json:"skillName"`
	SkillDescription string    `json:"skillDescription"`
	Backstory        string    `json:"backstory"`
	ImageURL         string    `json:"imageUrl"`
	BackColor        string    `json:"backColor"`
	BackText         string    `json:"backText"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type Project struct {
	Set   Set    `json:"set"`
	Theme Theme  `json:"theme"`
	Cards []Card `json:"cards"`
}

type CreateSetInput struct {
	ThemeID     string `json:"themeId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CardCount   int    `json:"cardCount"`
	Mode        string `json:"mode"`
}

type PatchSetInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Step        *int    `json:"step"`
}

type PatchCardInput struct {
	Type             *string `json:"type"`
	Name             *string `json:"name"`
	Title            *string `json:"title"`
	Rarity           *string `json:"rarity"`
	Role             *string `json:"role"`
	Cost             *int    `json:"cost"`
	Attack           *int    `json:"attack"`
	Health           *int    `json:"health"`
	Element          *string `json:"element"`
	SkillName        *string `json:"skillName"`
	SkillDescription *string `json:"skillDescription"`
	Backstory        *string `json:"backstory"`
	BackColor        *string `json:"backColor"`
	BackText         *string `json:"backText"`
}

type ExportCard struct {
	Index            int    `json:"index"`
	Type             string `json:"type"`
	Name             string `json:"name"`
	Title            string `json:"title"`
	Rarity           string `json:"rarity"`
	Role             string `json:"role"`
	Cost             int    `json:"cost"`
	Attack           int    `json:"attack"`
	Health           int    `json:"health"`
	Element          string `json:"element"`
	SkillName        string `json:"skillName"`
	SkillDescription string `json:"skillDescription"`
	Backstory        string `json:"backstory"`
	ImageURL         string `json:"imageUrl"`
	BackColor        string `json:"backColor"`
	BackText         string `json:"backText"`
}
