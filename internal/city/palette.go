package city

import "math"

// Period represents local time-of-day lighting band.
type Period string

const (
	PeriodNight Period = "night"
	PeriodDawn  Period = "dawn"
	PeriodDay   Period = "day"
	PeriodDusk  Period = "dusk"
)

// TimeOfDay classifies a 24-hour clock hour into night/dawn/day/dusk.
// Matches src/engine/palette.js exactly: night <5 or >=20, dawn <8, day <17, dusk <20.
func TimeOfDay(clock float64) Period {
	hour := math.Mod(math.Mod(clock, 24)+24, 24)
	if hour < 5 || hour >= 20 {
		return PeriodNight
	}
	if hour < 8 {
		return PeriodDawn
	}
	if hour < 17 {
		return PeriodDay
	}
	return PeriodDusk
}

// Palette holds all colors used to draw the city for a given theme and time of day.
type Palette struct {
	// Celestial & atmosphere
	Rim   RGB
	Disc  RGB
	Glow  RGB
	Haze  RGB
	River RGB

	// Architecture & lights
	Outlines   [4]RGB
	Lamps      [5]RGB
	Base       float64
	FrontEdge  RGB
	BackTower  RGB
	DarkWindow RGB
	FrontDark  RGB
	BrightLamp RGB

	// Landmarks & accents
	WheelRim    RGB
	WheelSpoke  RGB
	WheelHub    RGB
	WheelLeg    RGB
	CabinA      RGB
	CabinB      RGB
	ViaductDeck RGB
	ViaductWire RGB
	ViaductTop  RGB
	ViaductPost RGB
	Beacon      RGB
	Antenna     RGB
	TowerAccent RGB
	TowerFrame  RGB
	TrainBody   RGB
	TrainLamp   RGB
	StarBright  RGB
	StarMid     RGB
	StarDim     RGB
	StarDeep    RGB
	Bird        RGB
	RiverBank   RGB
	RiverBrace  RGB
	RiverBase   RGB

	// Sky & surface backgrounds (all dark enough to preserve crisp contrast)
	SkyZenith  RGB
	SkyHorizon RGB
	BuildingBG RGB
	WaterBG    RGB

	// UI chrome tints aligned with theme
	BarBG   RGB
	TileBG  RGB
	Accent  RGB
	Active  RGB
	TextFG  RGB
	MutedFG RGB
}

// ThemeID names a selectable sky color theme.
type ThemeID string

const (
	ThemeDotfiles ThemeID = "dotfiles"
	ThemeDuskPink ThemeID = "dusk-pink"
	ThemeDawn     ThemeID = "dawn"
	ThemeDeepBlue ThemeID = "deep-blue"
	ThemeNeon     ThemeID = "neon"
	ThemeAmber    ThemeID = "amber"
)

// ThemeInfo describes a sky theme for UI display and persistence.
type ThemeInfo struct {
	ID    ThemeID
	Label string
}

var themes = []ThemeInfo{
	{ID: ThemeDotfiles, Label: "dotfiles"},
	{ID: ThemeDuskPink, Label: "dusk pink"},
	{ID: ThemeDawn, Label: "dawn"},
	{ID: ThemeDeepBlue, Label: "deep blue"},
	{ID: ThemeNeon, Label: "neon"},
	{ID: ThemeAmber, Label: "amber"},
}

// AllThemes returns the ordered list of sky color themes.
func AllThemes() []ThemeInfo {
	out := make([]ThemeInfo, len(themes))
	copy(out, themes)
	return out
}

// NextTheme cycles to the next sky theme in order.
func NextTheme(current ThemeID) ThemeID {
	for i, t := range themes {
		if t.ID == current {
			return themes[(i+1)%len(themes)].ID
		}
	}
	return ThemeDotfiles
}

// ThemeLabel returns the display name of a theme ID.
func ThemeLabel(id ThemeID) string {
	for _, t := range themes {
		if t.ID == id {
			return t.Label
		}
	}
	return "dotfiles"
}

// ParseTheme validates a stored theme name, defaulting to ThemeDotfiles.
func ParseTheme(name string) ThemeID {
	for _, t := range themes {
		if string(t.ID) == name {
			return t.ID
		}
	}
	return ThemeDotfiles
}

// dotfilesBase builds the canonical Dotfiles film palette for a given time of day.
func dotfilesBase(period Period) Palette {
	p := Palette{
		FrontEdge:   Blue,
		BackTower:   Indigo,
		DarkWindow:  Indigo,
		FrontDark:   Slate,
		BrightLamp:  Pearl,
		WheelRim:    Lilac,
		WheelSpoke:  Periwinkle,
		WheelHub:    Rose,
		WheelLeg:    Ice,
		CabinA:      Gold,
		CabinB:      Peach,
		ViaductDeck: Peach,
		ViaductWire: Sky,
		ViaductTop:  Gold,
		ViaductPost: Lavender,
		Beacon:      Red,
		Antenna:     Rose,
		TowerAccent: Aqua,
		TowerFrame:  Blue,
		TrainBody:   Red,
		TrainLamp:   Gold,
		StarBright:  Pearl,
		StarMid:     Ice,
		StarDim:     Steel,
		StarDeep:    Indigo,
		Bird:        Ice,
		RiverBank:   Aqua,
		RiverBrace:  Blue,
		RiverBase:   Indigo,
		SkyZenith:   NightBG,
		SkyHorizon:  RGB{0x09, 0x11, 0x26},
		BuildingBG:  NightBG,
		WaterBG:     NightBG,
		BarBG:       BarBG,
		TileBG:      TileBG,
		Accent:      Teal,
		Active:      Active,
		TextFG:      Pearl,
		MutedFG:     Steel,
	}

	switch period {
	case PeriodNight:
		p.Rim = Pearl
		p.Disc = Gold
		p.Glow = Peach
		p.Haze = Indigo
		p.River = Sky
		p.Outlines = [4]RGB{Sky, Periwinkle, Lavender, Aqua}
		p.Lamps = [5]RGB{Aqua, Gold, Pearl, Peach, Ice}
		p.Base = 0.22
		p.SkyZenith = NightBG
		p.SkyHorizon = RGB{0x09, 0x11, 0x26}
	case PeriodDawn:
		p.Rim = Pearl
		p.Disc = Peach
		p.Glow = Gold
		p.Haze = Lilac
		p.River = Lavender
		p.Outlines = [4]RGB{Lavender, Peach, Periwinkle, Rose}
		p.Lamps = [5]RGB{Gold, Rose, Pearl, Ice, Aqua}
		p.Base = 0.12
		p.SkyZenith = RGB{0x10, 0x0d, 0x24}
		p.SkyHorizon = RGB{0x24, 0x15, 0x2c}
		p.WaterBG = RGB{0x0a, 0x09, 0x1a}
	case PeriodDay:
		p.Rim = Pearl
		p.Disc = Gold
		p.Glow = Ice
		p.Haze = Sky
		p.River = Aqua
		p.Outlines = [4]RGB{Aqua, Ice, Sky, Periwinkle}
		p.Lamps = [5]RGB{Pearl, Ice, Aqua, Gold, Sky}
		p.Base = 0.06
		p.SkyZenith = RGB{0x08, 0x15, 0x2c}
		p.SkyHorizon = RGB{0x11, 0x25, 0x45}
		p.WaterBG = RGB{0x06, 0x10, 0x22}
	default: // PeriodDusk
		p.Rim = Gold
		p.Disc = Rose
		p.Glow = Peach
		p.Haze = Rose
		p.River = Peach
		p.Outlines = [4]RGB{Peach, Rose, Lilac, Lavender}
		p.Lamps = [5]RGB{Peach, Gold, Lavender, Pearl, Rose}
		p.Base = 0.17
		p.SkyZenith = RGB{0x15, 0x0c, 0x24}
		p.SkyHorizon = RGB{0x2b, 0x13, 0x28}
		p.WaterBG = RGB{0x0d, 0x08, 0x18}
	}
	return p
}

// PaletteFor returns the active Palette for the given local clock hour and sky theme.
// Local time of day always modulates sky brightness and mood within the chosen theme.
func PaletteFor(clock float64, theme ThemeID) Palette {
	period := TimeOfDay(clock)
	p := dotfilesBase(period)

	switch theme {
	case "", ThemeDotfiles:
		return p

	case ThemeDuskPink:
		p.Rim = Gold
		p.Disc = Rose
		p.Glow = Peach
		p.Haze = Rose
		p.River = Peach
		p.Outlines = [4]RGB{Peach, Rose, Lavender, Lilac}
		p.Lamps = [5]RGB{Gold, Peach, Pearl, Rose, Aqua}
		p.BarBG = RGB{0x1a, 0x0e, 0x24}
		p.TileBG = RGB{0x13, 0x0a, 0x1c}
		p.BuildingBG = RGB{0x0c, 0x07, 0x14}
		p.Accent = Rose
		switch period {
		case PeriodNight:
			p.SkyZenith = RGB{0x14, 0x08, 0x1c}
			p.SkyHorizon = RGB{0x2e, 0x11, 0x2a}
			p.WaterBG = RGB{0x0f, 0x07, 0x16}
		case PeriodDawn:
			p.SkyZenith = RGB{0x1d, 0x0d, 0x28}
			p.SkyHorizon = RGB{0x3b, 0x18, 0x30}
			p.WaterBG = RGB{0x14, 0x0a, 0x1c}
		case PeriodDay:
			p.SkyZenith = RGB{0x22, 0x11, 0x30}
			p.SkyHorizon = RGB{0x40, 0x1b, 0x36}
			p.WaterBG = RGB{0x17, 0x0c, 0x22}
		default: // dusk
			p.SkyZenith = RGB{0x1a, 0x09, 0x22}
			p.SkyHorizon = RGB{0x3a, 0x14, 0x2c}
			p.WaterBG = RGB{0x12, 0x08, 0x19}
		}
		return p

	case ThemeDawn:
		p.Rim = Pearl
		p.Disc = Peach
		p.Glow = Gold
		p.Haze = Lilac
		p.River = Gold
		p.Outlines = [4]RGB{Lavender, Peach, Periwinkle, Gold}
		p.Lamps = [5]RGB{Gold, Pearl, Peach, Ice, Aqua}
		p.BarBG = RGB{0x17, 0x12, 0x29}
		p.TileBG = RGB{0x11, 0x0d, 0x20}
		p.BuildingBG = RGB{0x0b, 0x09, 0x17}
		p.Accent = Peach
		switch period {
		case PeriodNight:
			p.SkyZenith = RGB{0x10, 0x0d, 0x24}
			p.SkyHorizon = RGB{0x29, 0x19, 0x2b}
			p.WaterBG = RGB{0x0c, 0x0a, 0x1b}
		case PeriodDawn:
			p.SkyZenith = RGB{0x17, 0x13, 0x30}
			p.SkyHorizon = RGB{0x38, 0x22, 0x31}
			p.WaterBG = RGB{0x11, 0x0d, 0x22}
		case PeriodDay:
			p.SkyZenith = RGB{0x18, 0x19, 0x36}
			p.SkyHorizon = RGB{0x38, 0x27, 0x36}
			p.WaterBG = RGB{0x10, 0x11, 0x26}
		default: // dusk
			p.SkyZenith = RGB{0x16, 0x0f, 0x26}
			p.SkyHorizon = RGB{0x33, 0x1c, 0x28}
			p.WaterBG = RGB{0x0f, 0x0b, 0x1c}
		}
		return p

	case ThemeDeepBlue:
		p.Rim = Pearl
		p.Disc = Ice
		p.Glow = Sky
		p.Haze = Blue
		p.River = Aqua
		p.Outlines = [4]RGB{Aqua, Sky, Ice, Periwinkle}
		p.Lamps = [5]RGB{Aqua, Gold, Ice, Pearl, Sky}
		p.BarBG = RGB{0x08, 0x16, 0x2d}
		p.TileBG = RGB{0x06, 0x10, 0x22}
		p.BuildingBG = RGB{0x04, 0x0a, 0x17}
		p.Accent = Sky
		switch period {
		case PeriodNight:
			p.SkyZenith = RGB{0x03, 0x0b, 0x1c}
			p.SkyHorizon = RGB{0x0a, 0x1f, 0x3e}
			p.WaterBG = RGB{0x03, 0x0c, 0x1e}
		case PeriodDawn:
			p.SkyZenith = RGB{0x06, 0x12, 0x2a}
			p.SkyHorizon = RGB{0x10, 0x29, 0x4e}
			p.WaterBG = RGB{0x05, 0x10, 0x26}
		case PeriodDay:
			p.SkyZenith = RGB{0x07, 0x18, 0x36}
			p.SkyHorizon = RGB{0x12, 0x31, 0x5c}
			p.WaterBG = RGB{0x06, 0x14, 0x2e}
		default: // dusk
			p.SkyZenith = RGB{0x05, 0x10, 0x26}
			p.SkyHorizon = RGB{0x0d, 0x24, 0x46}
			p.WaterBG = RGB{0x04, 0x0e, 0x22}
		}
		return p

	case ThemeNeon:
		p.Rim = Pearl
		p.Disc = Rose
		p.Glow = Aqua
		p.Haze = Lilac
		p.River = Aqua
		p.Outlines = [4]RGB{Aqua, Rose, Lilac, Sky}
		p.Lamps = [5]RGB{Aqua, Rose, Gold, Pearl, Lavender}
		p.FrontEdge = Lilac
		p.TowerAccent = Rose
		p.RiverBank = Rose
		p.BarBG = RGB{0x14, 0x09, 0x2a}
		p.TileBG = RGB{0x0e, 0x06, 0x20}
		p.BuildingBG = RGB{0x08, 0x04, 0x14}
		p.Accent = Aqua
		p.Active = Rose
		switch period {
		case PeriodNight:
			p.SkyZenith = RGB{0x0b, 0x04, 0x1c}
			p.SkyHorizon = RGB{0x20, 0x09, 0x3a}
			p.WaterBG = RGB{0x09, 0x04, 0x18}
		case PeriodDawn:
			p.SkyZenith = RGB{0x12, 0x07, 0x29}
			p.SkyHorizon = RGB{0x2b, 0x0e, 0x45}
			p.WaterBG = RGB{0x0e, 0x06, 0x22}
		case PeriodDay:
			p.SkyZenith = RGB{0x13, 0x09, 0x30}
			p.SkyHorizon = RGB{0x2c, 0x12, 0x4c}
			p.WaterBG = RGB{0x0f, 0x08, 0x26}
		default: // dusk
			p.SkyZenith = RGB{0x12, 0x06, 0x24}
			p.SkyHorizon = RGB{0x2e, 0x0b, 0x3c}
			p.WaterBG = RGB{0x0d, 0x05, 0x1d}
		}
		return p

	case ThemeAmber:
		// Classic monochrome amber CRT phosphor terminal, modulated gently by time of day.
		amberBright := RGB{0xff, 0xf0, 0xc2}
		amberHot := RGB{0xff, 0xc4, 0x4d}
		amberMid := RGB{0xe0, 0x90, 0x20}
		amberWarm := RGB{0xb8, 0x6b, 0x14}
		amberDim := RGB{0x7d, 0x47, 0x0c}
		amberDeep := RGB{0x4d, 0x2b, 0x07}

		p.Rim = amberBright
		p.Disc = amberHot
		p.Glow = amberMid
		p.Haze = amberDim
		p.River = amberMid
		p.Outlines = [4]RGB{amberMid, amberWarm, amberHot, amberMid}
		p.Lamps = [5]RGB{amberHot, amberBright, amberMid, amberHot, amberWarm}
		p.FrontEdge = amberWarm
		p.BackTower = amberDim
		p.DarkWindow = amberDim
		p.FrontDark = amberDeep
		p.BrightLamp = amberBright
		p.WheelRim = amberWarm
		p.WheelSpoke = amberDim
		p.WheelHub = amberBright
		p.WheelLeg = amberMid
		p.CabinA = amberHot
		p.CabinB = amberBright
		p.ViaductDeck = amberMid
		p.ViaductWire = amberDim
		p.ViaductTop = amberHot
		p.ViaductPost = amberWarm
		p.Beacon = amberBright
		p.Antenna = amberHot
		p.TowerAccent = amberHot
		p.TowerFrame = amberWarm
		p.TrainBody = amberMid
		p.TrainLamp = amberBright
		p.StarBright = amberBright
		p.StarMid = amberHot
		p.StarDim = amberWarm
		p.StarDeep = amberDim
		p.Bird = amberMid
		p.RiverBank = amberHot
		p.RiverBrace = amberWarm
		p.RiverBase = amberDim
		p.BarBG = RGB{0x1c, 0x12, 0x04}
		p.TileBG = RGB{0x14, 0x0d, 0x03}
		p.BuildingBG = RGB{0x0a, 0x06, 0x01}
		p.Accent = amberHot
		p.Active = amberHot
		p.TextFG = amberBright
		p.MutedFG = amberWarm
		switch period {
		case PeriodNight:
			p.SkyZenith = RGB{0x0a, 0x06, 0x01}
			p.SkyHorizon = RGB{0x19, 0x0f, 0x03}
			p.WaterBG = RGB{0x09, 0x06, 0x01}
		case PeriodDawn:
			p.SkyZenith = RGB{0x10, 0x0a, 0x02}
			p.SkyHorizon = RGB{0x23, 0x15, 0x04}
			p.WaterBG = RGB{0x0d, 0x08, 0x02}
		case PeriodDay:
			p.SkyZenith = RGB{0x14, 0x0c, 0x03}
			p.SkyHorizon = RGB{0x28, 0x18, 0x05}
			p.WaterBG = RGB{0x10, 0x0a, 0x02}
		default: // dusk
			p.SkyZenith = RGB{0x11, 0x09, 0x02}
			p.SkyHorizon = RGB{0x24, 0x14, 0x04}
			p.WaterBG = RGB{0x0e, 0x08, 0x02}
		}
		return p
	}
	return p
}
