package geocoding

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
)

type localPlace struct {
	ID       string
	City     string
	District string
	Address  string
	Lat      float64
	Lng      float64
	Aliases  string
}

type localProvider struct {
	places []localPlace
}

// NewLocalProvider returns an in-process Persian location lookup provider
// covering major Iranian cities and neighborhoods. It requires no external API keys.
func NewLocalProvider() serviceinterface.LocationLookupProvider {
	return &localProvider{places: defaultIranianPlaces}
}

func (p *localProvider) ReverseGeocode(_ context.Context, lat, lng float64) (*dto.ReverseGeocodeResponse, error) {
	if len(p.places) == 0 {
		return &dto.ReverseGeocodeResponse{
			LocationName: "موقعیت انتخاب‌شده",
			Address:      fmt.Sprintf("%.5f, %.5f", lat, lng),
			Latitude:     lat,
			Longitude:    lng,
		}, nil
	}

	best := p.places[0]
	bestDist := HaversineKm(lat, lng, best.Lat, best.Lng)
	for _, pl := range p.places[1:] {
		d := HaversineKm(lat, lng, pl.Lat, pl.Lng)
		if d < bestDist {
			best = pl
			bestDist = d
		}
	}

	const maxKnownPlaceKm = 80.0
	if bestDist > maxKnownPlaceKm {
		return &dto.ReverseGeocodeResponse{
			LocationName: "موقعیت انتخاب‌شده",
			Address:      fmt.Sprintf("%.5f, %.5f", lat, lng),
			Latitude:     lat,
			Longitude:    lng,
		}, nil
	}

	return &dto.ReverseGeocodeResponse{
		LocationName: FormatLocationName(best.City, best.District, best.Address),
		City:         best.City,
		District:     best.District,
		Address:      best.Address,
		Latitude:     lat,
		Longitude:    lng,
	}, nil
}

func (p *localProvider) Search(_ context.Context, query string, limit int) ([]dto.LocationSearchItem, error) {
	qKey := NormalizeSearchKey(query)
	if qKey == "" || limit <= 0 {
		return []dto.LocationSearchItem{}, nil
	}
	tokens := strings.Fields(qKey)

	type scored struct {
		place localPlace
		score int
	}
	var matches []scored
	for _, pl := range p.places {
		cityKey := NormalizeSearchKey(pl.City)
		districtKey := NormalizeSearchKey(pl.District)
		addressKey := NormalizeSearchKey(pl.Address)
		aliasKey := NormalizeSearchKey(pl.Aliases)
		combined := strings.Join([]string{cityKey, districtKey, addressKey, aliasKey}, " ")

		allMatched := true
		for _, tok := range tokens {
			if !strings.Contains(combined, tok) {
				allMatched = false
				break
			}
		}
		if !allMatched {
			continue
		}

		score := 1
		switch {
		case districtKey == qKey || cityKey == qKey:
			score = 100
		case strings.HasPrefix(districtKey, qKey) || strings.HasPrefix(cityKey, qKey):
			score = 80
		case strings.Contains(districtKey, qKey):
			score = 60
		case strings.Contains(cityKey, qKey):
			score = 40
		case strings.Contains(addressKey, qKey):
			score = 20
		}
		matches = append(matches, scored{place: pl, score: score})
	}

	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].score > matches[j].score
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}

	items := make([]dto.LocationSearchItem, 0, len(matches))
	for _, m := range matches {
		pl := m.place
		items = append(items, dto.LocationSearchItem{
			ID:           pl.ID,
			LocationName: FormatLocationName(pl.City, pl.District, pl.Address),
			City:         pl.City,
			District:     pl.District,
			Address:      pl.Address,
			Latitude:     pl.Lat,
			Longitude:    pl.Lng,
		})
	}
	return items, nil
}

var defaultIranianPlaces = []localPlace{
	// Tehran neighborhoods
	{ID: "tehran-valiasr", City: "تهران", District: "ولیعصر", Address: "تهران، خیابان ولیعصر", Lat: 35.7219, Lng: 51.3347, Aliases: "valiasr ولی عصر"},
	{ID: "tehran-vanak", City: "تهران", District: "ونک", Address: "تهران، میدان ونک", Lat: 35.7575, Lng: 51.4100, Aliases: "vanak"},
	{ID: "tehran-tajrish", City: "تهران", District: "تجریش", Address: "تهران، میدان تجریش", Lat: 35.8044, Lng: 51.4342, Aliases: "tajrish"},
	{ID: "tehran-niavaran", City: "تهران", District: "نیاوران", Address: "تهران، نیاوران", Lat: 35.8147, Lng: 51.4694, Aliases: "niavaran"},
	{ID: "tehran-saadat-abad", City: "تهران", District: "سعادت‌آباد", Address: "تهران، سعادت‌آباد", Lat: 35.7819, Lng: 51.3752, Aliases: "saadat abad"},
	{ID: "tehran-shahrak-gharb", City: "تهران", District: "شهرک غرب", Address: "تهران، شهرک غرب", Lat: 35.7581, Lng: 51.3742, Aliases: "shahrak gharb"},
	{ID: "tehran-punak", City: "تهران", District: "پونک", Address: "تهران، پونک", Lat: 35.7644, Lng: 51.3344, Aliases: "punak ponak"},
	{ID: "tehran-sadeghiyeh", City: "تهران", District: "صادقیه", Address: "تهران، فلکه دوم صادقیه", Lat: 35.7228, Lng: 51.3350, Aliases: "sadeghiyeh ارمیا"},
	{ID: "tehran-sattarkhan", City: "تهران", District: "ستارخان", Address: "تهران، خیابان ستارخان", Lat: 35.7186, Lng: 51.3622, Aliases: "sattarkhan"},
	{ID: "tehran-enghelab", City: "تهران", District: "انقلاب", Address: "تهران، میدان انقلاب", Lat: 35.7011, Lng: 51.3911, Aliases: "enghelab"},
	{ID: "tehran-azadi", City: "تهران", District: "آزادی", Address: "تهران، میدان آزادی", Lat: 35.6997, Lng: 51.3381, Aliases: "azadi"},
	{ID: "tehran-yousef-abad", City: "تهران", District: "یوسف‌آباد", Address: "تهران، یوسف‌آباد", Lat: 35.7361, Lng: 51.4044, Aliases: "yousef abad"},
	{ID: "tehran-amir-abad", City: "تهران", District: "امیرآباد", Address: "تهران، کارگر شمالی، امیرآباد", Lat: 35.7289, Lng: 51.3894, Aliases: "amir abad"},
	{ID: "tehran-jordan", City: "تهران", District: "جردن", Address: "تهران، بلوار نلسون ماندلا (جردن)", Lat: 35.7686, Lng: 51.4169, Aliases: "jordan نلسون ماندلا آفریقا"},
	{ID: "tehran-pasdaran", City: "تهران", District: "پاسداران", Address: "تهران، خیابان پاسداران", Lat: 35.7744, Lng: 51.4644, Aliases: "pasdaran"},
	{ID: "tehran-heravi", City: "تهران", District: "هروی", Address: "تهران، میدان هروی", Lat: 35.7689, Lng: 51.4775, Aliases: "heravi"},
	{ID: "tehran-tehranpars", City: "تهران", District: "تهرانپارس", Address: "تهران، فلکه اول تهرانپارس", Lat: 35.7311, Lng: 51.5292, Aliases: "tehranpars تهران پارس"},
	{ID: "tehran-narmak", City: "تهران", District: "نارمک", Address: "تهران، میدان نبوت (نارمک)", Lat: 35.7325, Lng: 51.4914, Aliases: "narmak هفت حوض"},
	{ID: "tehran-piroozi", City: "تهران", District: "پیروزی", Address: "تهران، خیابان پیروزی", Lat: 35.6911, Lng: 51.4678, Aliases: "piroozi"},
	{ID: "tehran-ekbatan", City: "تهران", District: "اکباتان", Address: "تهران، شهرک اکباتان", Lat: 35.7069, Lng: 51.3094, Aliases: "ekbatan"},
	{ID: "tehran-gholhak", City: "تهران", District: "قلهک", Address: "تهران، قلهک", Lat: 35.7747, Lng: 51.4383, Aliases: "gholhak"},
	{ID: "tehran-zaferaniyeh", City: "تهران", District: "زعفرانیه", Address: "تهران، زعفرانیه", Lat: 35.8058, Lng: 51.4161, Aliases: "zaferaniyeh"},
	{ID: "tehran-elahiyeh", City: "تهران", District: "الهیه", Address: "تهران، الهیه", Lat: 35.7928, Lng: 51.4281, Aliases: "elahiyeh فرشته"},
	{ID: "tehran-abbas-abad", City: "تهران", District: "عباس‌آباد", Address: "تهران، خیابان بهشتی (عباس‌آباد)", Lat: 35.7294, Lng: 51.4267, Aliases: "abbas abad بهشتی"},
	{ID: "tehran-gisha", City: "تهران", District: "گیشا", Address: "تهران، کوی نصر (گیشا)", Lat: 35.7336, Lng: 51.3750, Aliases: "gisha کوی نصر"},
	{ID: "tehran-marzdaran", City: "تهران", District: "مرزداران", Address: "تهران، بلوار مرزداران", Lat: 35.7369, Lng: 51.3489, Aliases: "marzdaran"},
	{ID: "tehran-jannat-abad", City: "تهران", District: "جنت‌آباد", Address: "تهران، جنت‌آباد", Lat: 35.7564, Lng: 51.3064, Aliases: "jannat abad"},
	{ID: "tehran-haft-tir", City: "تهران", District: "هفت‌تیر", Address: "تهران، میدان هفت‌تیر", Lat: 35.7172, Lng: 51.4256, Aliases: "haft tir"},
	{ID: "tehran-fatemi", City: "تهران", District: "فاطمی", Address: "تهران، میدان فاطمی", Lat: 35.7192, Lng: 51.4044, Aliases: "fatemi"},
	{ID: "tehran-baharestan", City: "تهران", District: "بهارستان", Address: "تهران، میدان بهارستان", Lat: 35.6914, Lng: 51.4331, Aliases: "baharestan"},
	{ID: "tehran-bazar", City: "تهران", District: "بازار", Address: "تهران، بازار بزرگ", Lat: 35.6756, Lng: 51.4214, Aliases: "bazar ۱۵ خرداد"},
	{ID: "tehran-farmanieh", City: "تهران", District: "فرمانیه", Address: "تهران، فرمانیه", Lat: 35.7989, Lng: 51.4661, Aliases: "farmanieh"},
	{ID: "tehran-mirdamad", City: "تهران", District: "میرداماد", Address: "تهران، بلوار میرداماد", Lat: 35.7600, Lng: 51.4342, Aliases: "mirdamad"},
	{ID: "tehran-zafar", City: "تهران", District: "ظفر", Address: "تهران، خیابان دستگردی (ظفر)", Lat: 35.7664, Lng: 51.4306, Aliases: "zafar دستگردی"},
	{ID: "tehran-sohrevardi", City: "تهران", District: "سهروردی", Address: "تهران، خیابان سهروردی", Lat: 35.7303, Lng: 51.4419, Aliases: "sohrevardi"},
	{ID: "tehran-seyyed-khandan", City: "تهران", District: "سیدخندان", Address: "تهران، پل سیدخندان", Lat: 35.7444, Lng: 51.4481, Aliases: "seyyed khandan سید خندان"},
	{ID: "tehran-karimkhan", City: "تهران", District: "کریمخان", Address: "تهران، بلوار کریمخان زند", Lat: 35.7103, Lng: 51.4142, Aliases: "karimkhan"},
	{ID: "tehran-ferdowsi", City: "تهران", District: "فردوسی", Address: "تهران، میدان فردوسی", Lat: 35.7014, Lng: 51.4192, Aliases: "ferdowsi"},
	{ID: "tehran-keshavarz", City: "تهران", District: "بلوار کشاورز", Address: "تهران، بلوار کشاورز", Lat: 35.7114, Lng: 51.3992, Aliases: "keshavarz"},
	{ID: "tehran-chitgar", City: "تهران", District: "چیتگر", Address: "تهران، دریاچه چیتگر", Lat: 35.7475, Lng: 51.2094, Aliases: "chitgar منطقه ۲۲"},
	{ID: "tehran-shahr-rey", City: "تهران", District: "شهرری", Address: "تهران، شهرری", Lat: 35.5936, Lng: 51.4383, Aliases: "shahr rey شهر ری"},

	// Major Iranian cities & neighborhoods
	{ID: "karaj-azimiyeh", City: "کرج", District: "عظیمیه", Address: "کرج، عظیمیه", Lat: 35.8439, Lng: 51.0072, Aliases: "karaj azimiyeh"},
	{ID: "karaj-gohardasht", City: "کرج", District: "گوهردشت", Address: "کرج، گوهردشت", Lat: 35.8472, Lng: 50.9675, Aliases: "karaj gohardasht رجایی شهر"},
	{ID: "karaj-mehrshahr", City: "کرج", District: "مهرشهر", Address: "کرج، مهرشهر", Lat: 35.8056, Lng: 50.9039, Aliases: "karaj mehrshahr"},
	{ID: "mashhad-ahmadabad", City: "مشهد", District: "احمدآباد", Address: "مشهد، بلوار احمدآباد", Lat: 36.2906, Lng: 59.5664, Aliases: "mashhad ahmadabad"},
	{ID: "mashhad-vakilabad", City: "مشهد", District: "وکیل‌آباد", Address: "مشهد، بلوار وکیل‌آباد", Lat: 36.3228, Lng: 59.4953, Aliases: "mashhad vakilabad"},
	{ID: "mashhad-sajjad", City: "مشهد", District: "سجاد", Address: "مشهد، بلوار سجاد", Lat: 36.3186, Lng: 59.5553, Aliases: "mashhad sajjad"},
	{ID: "isfahan-chaharbagh", City: "اصفهان", District: "چهارباغ", Address: "اصفهان، خیابان چهارباغ", Lat: 32.6546, Lng: 51.6680, Aliases: "isfahan esfahan chaharbagh"},
	{ID: "isfahan-jolfa", City: "اصفهان", District: "جلفا", Address: "اصفهان، محله جلفا", Lat: 32.6347, Lng: 51.6561, Aliases: "isfahan jolfa"},
	{ID: "isfahan-mardavij", City: "اصفهان", District: "مرداویج", Address: "اصفهان، مرداویج", Lat: 32.6203, Lng: 51.6714, Aliases: "isfahan mardavij"},
	{ID: "shiraz-eram", City: "شیراز", District: "ارم", Address: "شیراز، بلوار ارم", Lat: 29.6358, Lng: 52.5256, Aliases: "shiraz eram"},
	{ID: "shiraz-maaliabad", City: "شیراز", District: "معالی‌آباد", Address: "شیراز، بلوار معالی‌آباد", Lat: 29.6717, Lng: 52.4706, Aliases: "shiraz maaliabad"},
	{ID: "shiraz-afifabad", City: "شیراز", District: "عفیف‌آباد", Address: "شیراز، خیابان عفیف‌آباد", Lat: 29.6225, Lng: 52.5117, Aliases: "shiraz afifabad"},
	{ID: "tabriz-valiasr", City: "تبریز", District: "ولیعصر", Address: "تبریز، کوی ولیعصر", Lat: 38.0597, Lng: 46.3608, Aliases: "tabriz valiasr"},
	{ID: "tabriz-elgoli", City: "تبریز", District: "ائل‌گلی", Address: "تبریز، پارک ائل‌گلی", Lat: 38.0258, Lng: 46.3653, Aliases: "tabriz elgoli"},
	{ID: "qom-center", City: "قم", District: "صفاییه", Address: "قم، خیابان صفاییه", Lat: 34.6367, Lng: 50.8764, Aliases: "qom"},
	{ID: "ahvaz-kianpars", City: "اهواز", District: "کیانپارس", Address: "اهواز، کیانپارس", Lat: 31.3458, Lng: 48.6786, Aliases: "ahvaz kianpars"},
	{ID: "rasht-golsar", City: "رشت", District: "گلسار", Address: "رشت، بلوار گلسار", Lat: 37.2969, Lng: 49.5789, Aliases: "rasht golsar"},
	{ID: "yazd-safaiyeh", City: "یزد", District: "صفائیه", Address: "یزد، صفائیه", Lat: 31.8492, Lng: 54.3672, Aliases: "yazd"},
	{ID: "kerman-azar", City: "کرمان", District: "جمهوری", Address: "کرمان، بلوار جمهوری", Lat: 30.2839, Lng: 57.0834, Aliases: "kerman"},
	{ID: "sari-center", City: "ساری", District: "فرهنگ", Address: "ساری، خیابان فرهنگ", Lat: 36.5633, Lng: 53.0601, Aliases: "sari"},
	{ID: "urmia-center", City: "ارومیه", District: "امام", Address: "ارومیه، خیابان امام", Lat: 37.5527, Lng: 45.0761, Aliases: "urmia"},
	{ID: "hamedan-center", City: "همدان", District: "بصیرت", Address: "همدان، میدان آرامگاه بوعلی", Lat: 34.7981, Lng: 48.5146, Aliases: "hamedan"},
	{ID: "kish-center", City: "کیش", District: "مرکز شهر", Address: "جزیره کیش، بلوار ساحلی", Lat: 26.5578, Lng: 54.0194, Aliases: "kish"},
}
