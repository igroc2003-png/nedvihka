package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"strconv"
	"regexp"
    "time"
	"bytes"
	"io"
	//"reflect"
	
	"encoding/json"
	"encoding/base64"
	
	"net/http"
	
	
	
	"log"

	
	maxbot "github.com/max-messenger/max-bot-api-client-go"
	"github.com/max-messenger/max-bot-api-client-go/schemes"
	
    _ "github.com/mattn/go-sqlite3"
)






// ================== ГЛОБАЛЬНЫЕ ПЕРЕМЕННЫЕ ==================
const GEO_DB = "geo.db"
const DB_FILE = "bot.db"

const YOOKASSA_SHOP_ID = "1262924"
const YOOKASSA_SECRET_KEY = "live_vhNMjcNeJhnHG0HcBFjCXV1c97DM3Wbgi1Eg-ZHyLmA"
const ADMIN_ID int64 = 305577365
const SUPPORT_URL = "https://max.ru/u/f9LHodD0cOKiKzr7C6wGuyRkZ-dyLuqHqXoQ1IxbhnV0yhJ9DLfhXrjZIfw"
const RETURN_URL = "https://max.ru/id420105283818_3_bot"




var users = make(map[int64]*UserState)

var lastActivity = make(map[int64]int64)
var lastActivityCache = make(map[int64]time.Time)



type UserState struct {
    ChatID int64
    Name   string
    Gender string
    City   string
    Region string
    Tz     string
    Phone  string
    Max    string
    Step   string
	FilterCity   string
    FilterRegion string
    Photo  *schemes.PhotoTokens
    PhotoURL string



    // ПОЛЯ ОБЪЕКТА НЕДВИЖИМОСТИ
    ObjAction       string   // действие с объектом, например "продажа"
    ObjCategory     string   // категория объекта, например "квартира"
    ObjRooms        int      // количество комнат
    ObjPrice        int      // цена объекта
    ObjPhotos       []string // фото объекта
	ObjWindows      string   // Куда окна
    ObjStreet       string   // улица
    ObjHouseNumber  string   // номер дома / квартиры
    ObjFloor        int      // этаж
    ObjFloorsTotal  int      // количество этажей в доме
    ObjAreaTotal    float64  // общая площадь
    ObjAreaKitchen  float64  // площадь кухни
    ObjAreaLiving   float64  // жилая площадь
    ObjRoomType     string   // тип комнат (изолированные, смежные, проходные)
    ObjBathroom     string   // тип санузла
    ObjBalcony      string   // тип балкона
    ObjGarageType   string   // тип гаража
    ObjHouseType    string   // тип дома (панельный, кирпичный и т.д.)
    ObjSecurity     string   // охрана (Да / Нет)
    ObjYearBuilt    int      // год постройки
    ObjDescription  *string  // описание объекта
    ObjSaleType     string   // способ продажи (Свободная / Аукцион / Ипотека)
	ObjRepair       string
	ObjLandArea     float64
	ObjApartmentNumber string
	ObjHouse  string
    ObjApartment string
	
	
	
	IsEditing        bool      // для универсального редактирования
	EditObjectID     int
	CurrentObjectID int
	ViewObjectID int
	    
    EditField string     // какое поле редактируем
	
	CityContext string //для города
	
	UseFree bool
    
}



// ================== ПЛАТЕЖИ (YooKassa) ==================

// Контексты API для пользователей (если нужно отправлять ответ позже)
//var contexts = map[int64]*maxbot.Api{}

// Ответ от YooKassa
type PaymentResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`

	Confirmation struct {
		Type string `json:"type"`
		URL  string `json:"confirmation_url"`
	} `json:"confirmation"`
}


// Сумма платежа
type Amount struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

// Подтверждение оплаты
type Confirmation struct {
	Type      string `json:"type"`
	ReturnURL string `json:"return_url"`
}

// Запрос на создание платежа
type PaymentRequest struct {
	Amount       Amount                 `json:"amount"`
	Capture      bool                   `json:"capture"`
	Description  string                 `json:"description"`
	Confirmation Confirmation           `json:"confirmation"`
	Metadata     map[string]interface{} `json:"metadata"`
}








//Объект
type Object struct {
    ID        int
    OwnerID   int64

    Action   string
    Category string

    City   string
    Region string
    Street string
    House  string
    Apartment string

    Rooms       int
    AreaTotal   float64
    AreaKitchen float64
    AreaLiving  float64

    Floor       int
    FloorsTotal int

    HouseType string
    YearBuilt int

    SaleType string
    Repair   string
    Bathroom string
    Balcony  string
    Windows  string
    RoomType string
	
	GarageType string

    Price int

    Security string
    LandArea float64

    Description string
	
	PhotoCount int

    Photos []string
}

//для админ панели статистика
type Stats struct {
	UsersTotal int
	Males      int
	Females    int

	BoughtTotal int

	ObjectsTotal int

	SellTotal        int
	SellKvartira     int
	SellHouse        int
	SellGarage       int
	SellLand         int
	SellCommercial   int

	RentTotal        int
	RentKvartira     int
	RentHouse        int
	RentGarage       int
	RentLand         int
	RentCommercial   int

	Online int
}



//для ссылки макс
var maxRegex = regexp.MustCompile(`https://max\.ru/u/[^\s]+`)

///последовательность шагов
var objectFlows = map[string][]string{

    // ================= КВАРТИРА =================
    "kvartira": {
        "obj_city",          // город
		"obj_street",        // улица
        "obj_house",         // номер дома
        "obj_apartment",     // квартира

        "obj_rooms",         // количество комнат
        "obj_area_total",    // общая площадь
        "obj_area_kitchen",  // площадь кухни
        "obj_area_living",   // жилая площадь

        "obj_floor",         // этаж
        "obj_floors_total",  // этажей в доме

        "obj_rooms_type",    // тип комнат (изолированные и т.д.)
        "obj_bathroom",      // санузел
        "obj_balcony",       // балкон
        "obj_windows",       // окна
        "obj_repair",        // ремонт

        "obj_sale_type",     // способ продажи
        "obj_house_type",    // тип дома (панель/кирпич)
        "obj_year_built",    // год постройки

        "obj_security",      // охрана (да/нет)

        "obj_description",   // описание
        "obj_price",         // цена
        "obj_photo",         // фото
    },

    // ================= ДОМ =================
    "house": {
        "obj_city",          // город
		"obj_street",        // улица
        "obj_house",         // номер дома

        "obj_land_area",     // площадь участка (сотки)
		"obj_area_total",    // общая площадь дома
		
		"obj_rooms",         // количество комнат
        "obj_area_kitchen",  // площадь кухни
        "obj_area_living",   // жилая площадь
		
        "obj_floors_total",  // этажей
        "obj_house_type",    // тип дома
        "obj_year_built",    // год

        "obj_security",      // охрана

        "obj_description",
        "obj_price",
        "obj_photo",
    },

    // ================= ГАРАЖ =================
    "garage": {
        "obj_city",          // город
		"obj_street",        // улица
        
        "obj_garage_type",   // тип гаража (металл/капитальный)
        "obj_area_total",     // площадь гаража

        "obj_security",      // охрана

        "obj_description",
        "obj_price",
        "obj_photo",
    },

    // ================= УЧАСТОК =================
    "land": {
	    "obj_city",          // город
        "obj_street",        // улица / локация

        "obj_land_area",     // площадь в сотках

        "obj_security",      // охрана

        "obj_description",
        "obj_price",
        "obj_photo",
    },

    // ================= КОММЕРЦИЯ =================
    "commercial": {
        "obj_city",          // город
		"obj_street",        // улица
        "obj_house",         // номер дома
        "obj_apartment",     // номер офиса

        "obj_rooms",         // количество комнат
        "obj_area_total",    // общая площадь
        "obj_area_kitchen",  // площадь кухни
        
        "obj_floor",         // этаж
        "obj_floors_total",  // этажей в доме

        "obj_rooms_type",    // тип комнат (изолированные и т.д.)
        "obj_bathroom",      // санузел
        "obj_balcony",       // балкон
        "obj_windows",       // окна
        "obj_repair",        // ремонт

        "obj_sale_type",     // способ продажи
        "obj_house_type",    // тип дома (панель/кирпич)
        "obj_year_built",    // год постройки

        "obj_security",      // охрана (да/нет)

        "obj_description",   // описание
        "obj_price",         // цена
        "obj_photo",         // фото
    },
}





// База городов и основная база
var geoDB *sql.DB
var db *sql.DB

func initGeoDB() {
	var err error

	geoDB, err = sql.Open("sqlite3", GEO_DB)
	if err != nil {
		log.Fatal("❌ Не удалось открыть geo.db:", err)
	}

	if err = geoDB.Ping(); err != nil {
		log.Fatal("❌ geo.db не отвечает:", err)
	}

	fmt.Println("🌍 geo.db подключена")
}


// ================== MAIN ==================

func main() {
	ctx := context.Background()

	token := "f9LHodD0cOJms8PKDwOoHIU3jW1uJ3DYsg9fXkEOE_ZM-8bUCp8ZBrdzxWegV1SGEAUjeb0IZ98CWrSGoYdx"

	api, err := maxbot.New(token)
	if err != nil {
		panic(err)
	}

	// Запуск фоновых процессов
	go startActivityUpdater() // проверка онлайн
	go pollPaymentsYooKassa(api)
    //fmt.Println("ONLINE:", getOnlineCount())

	initDB()
	initGeoDB()

	defer db.Close()
	defer geoDB.Close()
	
	fmt.Println("🚀 Бот запущен")

	for upd := range api.GetUpdates(ctx) {
		switch u := upd.(type) {

		case *schemes.BotStartedUpdate:
			chatID := u.ChatId  // правильно
			commonStartHandler(ctx, api, chatID)

		case *schemes.MessageCreatedUpdate:
			handleMessage(ctx, api, u)

		case *schemes.MessageCallbackUpdate:
			handleCallback(ctx, api, u)
		}
	}
	
}

// ================== ОБРАБОТКА СООБЩЕНИЙ ==================

// ========================================================
// handleMessage — обработка обычного текста
// ========================================================
func handleMessage(ctx context.Context, api *maxbot.Api, upd *schemes.MessageCreatedUpdate) {
   

   chatID := upd.Message.Recipient.ChatId
    text := upd.Message.Body.Text
    attachments := upd.Message.Body.Attachments

    state, ok := users[chatID]
    if !ok {
        state = &UserState{ChatID: chatID}
        users[chatID] = state
    }

    //fmt.Println("[MESSAGE]", chatID, "STEP:", state.Step, "TEXT:", text)
	
	

    // ===== СТАРТ =====
    if text == "/start" || text == "Начать" {
        commonStartHandler(ctx, api, chatID)
        return
    }

    // ================== 📸 ФОТО ==================
	if state.Step == "obj_photo" || state.Step == "edit_photos_obj" {

		//fmt.Println("📸 STEP PHOTO MODE:", state.Step)

		if len(attachments) > 0 {

			added := 0

			for _, a := range attachments {
				photo, ok := a.(*schemes.PhotoAttachment)
				if !ok {
					continue
				}

				if len(state.ObjPhotos) >= 25 {
					sendMessage(ctx, api, chatID, "❌ Достигнут лимит 25 фото")
					break
				}

				state.ObjPhotos = append(state.ObjPhotos, photo.Payload.Token)
				added++
			}

			if added > 0 {

				// ================= СОЗДАНИЕ =================
				if state.Step == "obj_photo" {

					sendMessageWithKeyboard(ctx, api, chatID,
						fmt.Sprintf("✅ Добавлено: %d\n📊 Всего: %d/25\n\nОтправь ещё фото или нажми 'Готово'",
							added,
							len(state.ObjPhotos),
						),
						getPhotoKeyboard(),
					)
				}

				// ================= РЕДАКТИРОВАНИЕ =================
				if state.Step == "edit_photos_obj" {

					sendMessageWithKeyboard(ctx, api, chatID,
						fmt.Sprintf("📸 Добавлено к объекту: %d\n📊 Всего в буфере: %d\n\nНажми 'Готово чтобы сохранить фото'",
							added,
							len(state.ObjPhotos),
						),
						getPhotoKeyboard(),
					)
				}
			}

			return
		}

		sendMessageWithKeyboard(ctx, api, chatID,
			fmt.Sprintf("📊 Всего: %d/25\n\nОтправь фото",
				len(state.ObjPhotos),
			),
			getPhotoKeyboard(),
		)
		return
	}

    // ================== 👤 ПРОФИЛЬ (ВАЖНО: ДО processStep) ==================
    if processProfileCreationEdit(ctx, api, chatID, state, text, attachments, "") {
        return
    }

    // ================== 🔥 FSM ==================
    if processStep(ctx, api, chatID, text, "") {
        return
    }

    // ================== 🔹 ОСТАЛЬНОЕ ==================
    if state.Step != "" {
        handleTextStep(ctx, api, chatID, text, state)
        return
    }
}


// ================== ГЛАВНОЕ МЕНЮ ==================
func main_menu(ctx context.Context, api *maxbot.Api, chatID int64, state *UserState) {
	// Обновляем активность пользователя
	updateLastActivity(chatID)
	db.Exec("PRAGMA wal_checkpoint(FULL);")
	// Загружаем фото (если есть)
    photo, photoErr := api.Uploads.UploadPhotoFromFile(ctx, "2.png")
    if photoErr != nil {
        log.Println("Фото не найдено, отправим меню без картинки:", photoErr)
    }

    // Загружаем профиль пользователя
    profile, err := loadProfileFromDB(chatID)
    if err != nil {
        log.Println("Ошибка загрузки профиля:", err)
        sendMessage(ctx, api, chatID, "❌ Ошибка при загрузке анкеты")
        return
    }


	//фильтр город
	cityText := "🌍 Все города"

	if profile.FilterCity != "" {
		if profile.FilterRegion != "" {
			cityText = fmt.Sprintf("🏙 %s (%s)", profile.FilterCity, profile.FilterRegion)
		} else {
			cityText = fmt.Sprintf("🏙 %s", profile.FilterCity)
		}
	} else if profile.FilterRegion != "" {
		cityText = fmt.Sprintf("🌍 %s", profile.FilterRegion)
	}



    // Определяем emoji для анкеты
    emoji := "👤"
    switch profile.Gender {
    case "Мужской", "М":
        emoji = "👨"
    case "Женский", "Ж":
        emoji = "👩"
    }

    // Создаём клавиатуру
    kb := api.Messages.NewKeyboardBuilder()

    // 1-й ряд
    kb.AddRow().
        AddCallback("🏠 Купить", schemes.DEFAULT, "buy_menu").
        AddCallback("💸 Продать", schemes.DEFAULT, "sell_menu")

    // 2-й ряд
    kb.AddRow().
        AddCallback("📦 Снять", schemes.DEFAULT, "rent_in_menu").
        AddCallback("📤 Сдать", schemes.DEFAULT, "rent_out_menu")

    // 3-й ряд
    kb.AddRow().
        AddCallback(emoji+" Анкета", schemes.DEFAULT, "anketa").
        AddLink("🆘 Поддержка", schemes.DEFAULT, SUPPORT_URL)

    // 4-й ряд
	kb.AddRow().AddCallback("—— 🌍 Фильтр города ——", schemes.DEFAULT, "filter_null")
    kb.AddRow().AddCallback(cityText, schemes.DEFAULT, "filter_city")

	// 5-й ряд для админа
    if chatID == ADMIN_ID {
        kb.AddRow().
            AddCallback("⚙ Админ панель", schemes.DEFAULT, "admin_panel")
    }

    // Создаём сообщение
    msg := maxbot.NewMessage()
    msg.SetChat(chatID)
    if photoErr == nil {
        msg.AddPhoto(photo) // Добавляем фото только если загрузилось
    }
    msg.SetText("🔑 Главное меню. Выберите действие:")
    msg.AddKeyboard(kb)

    // Отправка сообщения
    sendErr := api.Messages.Send(ctx, msg)
    if sendErr != nil {
        log.Println("Ошибка отправки меню:", sendErr)
    }
	
}






func getCategoryKeyboard(chatID int64, action string) *maxbot.Keyboard {

	kb := &maxbot.Keyboard{}

	kv := countUserObjectsByCategory(chatID, action, "kvartira")
	house := countUserObjectsByCategory(chatID, action, "house")
	garage := countUserObjectsByCategory(chatID, action, "garage")
	land := countUserObjectsByCategory(chatID, action, "land")
	commercial := countUserObjectsByCategory(chatID, action, "commercial")

	kb.AddRow().
		AddCallback(fmt.Sprintf("🏢 Квартира (%d)", kv), schemes.DEFAULT, action+"_kvartira")

	kb.AddRow().
		AddCallback(fmt.Sprintf("🏠 Дом (%d)", house), schemes.DEFAULT, action+"_house")

	kb.AddRow().
		AddCallback(fmt.Sprintf("🚗 Гараж (%d)", garage), schemes.DEFAULT, action+"_garage")

	kb.AddRow().
		AddCallback(fmt.Sprintf("🌿 Участок (%d)", land), schemes.DEFAULT, action+"_land")

	kb.AddRow().
		AddCallback(fmt.Sprintf("🏬 Коммерция (%d)", commercial), schemes.DEFAULT, action+"_commercial")

	kb.AddRow().
		AddCallback("⬅️ Назад", schemes.DEFAULT, "main_menu")

	return kb
}

func countUserObjectsByCategory(chatID int64, action, category string) int {
	var count int

	err := db.QueryRow(`
		SELECT COUNT(*) 
		FROM objects 
		WHERE owner_id=? AND action=? AND category=?`,
		chatID, action, category,
	).Scan(&count)

	if err != nil {
		return 0
	}

	return count
}


// ================== ОТПРАВКА МЕНЮ ==================

func sendMainMenu(ctx context.Context, api *maxbot.Api, chatID int64) {
    // Загружаем профиль
    profile, err := loadProfileFromDB(chatID)
    if err != nil {
        //fmt.Println("Ошибка загрузки профиля:", err)
    }

    // Если нет профиля — создаём
    if profile == nil {
        //fmt.Println("Профиль не найден, создаём новый")
        createProfile(chatID)

        profile, _ = loadProfileFromDB(chatID)
        if profile == nil {
            msg := maxbot.NewMessage().
                SetChat(chatID).
                SetText("Добро пожаловать! Ваша анкета создаётся...")

            api.Messages.Send(ctx, msg)
            return
        }
    }

    // Обновляем кэш
    users[chatID] = profile

    // Генерируем меню и **отправляем его внутри main_menu**
    main_menu(ctx, api, chatID, profile)

    // ❌ Не нужно отправлять ещё одно пустое сообщение!
}

// ================== Профиль ==================
func showUserProfile(ctx context.Context, api *maxbot.Api, chatID int64, keyboard *maxbot.Keyboard) {
	profile, err := loadProfileFromDB(chatID)
	if err != nil {
		sendMessage(ctx, api, chatID, "❌ Ошибка при загрузке анкеты")
		return
	}

	if profile == nil {
		sendMessage(ctx, api, chatID, "Анкета ещё не создана")
		return
	}

	users[chatID] = profile

	msg := maxbot.NewMessage().SetChat(chatID)

	if profile.PhotoURL != "" {
		msg.AddPhoto(&schemes.PhotoTokens{
			Photos: map[string]schemes.PhotoToken{
				"0": {Token: profile.PhotoURL},
			},
		})
	}

	emoji := "👤"
	switch profile.Gender {
	case "Мужской", "М":
		emoji = "👨"
	case "Женский", "Ж":
		emoji = "👩"
	}

	msg.SetText(fmt.Sprintf(
		"%s 📝 Данные для связи:\n\n"+
			"Имя: %s\n"+
			"Пол: %s\n"+
			"Город: %s (%s)\n"+
			"Телефон: %s\n",
			
		emoji,
		profile.Name,
		profile.Gender,
		profile.City,
		profile.Region,
		profile.Phone,
		
	))

	if keyboard != nil {
		msg.AddKeyboard(keyboard)
	}

	if err := api.Messages.Send(ctx, msg); err != nil {
		log.Println("Ошибка отправки профиля:", err)
	}
}

// Меню существующей анкеты
func sendProfileMenu(profile *UserState) *maxbot.Keyboard {
	kb := &maxbot.Keyboard{}

	// 1-я строка — ссылка
	if profile.Max != "" {
		kb.AddRow().
			AddLink("🔗 Написать в MAX", schemes.DEFAULT, profile.Max)
	}

	// 2-я строка
	kb.AddRow().
		AddCallback("✏️ Редактировать", schemes.DEFAULT, "edit_profile").
		AddCallback("⬅️ Назад", schemes.DEFAULT, "back_to_menu")

	return kb
}
// Меню существующей анкеты гостя
func sendProfileMenuGosti(profile *UserState) *maxbot.Keyboard {
	kb := &maxbot.Keyboard{}
	kb.AddRow().
	    AddLink("🔗 Написать в MAX", schemes.DEFAULT, profile.Max).
		AddCallback("⬅️ Назад", schemes.DEFAULT, "back_to_menu")
	return kb
}

// ================== РЕДАКТИРОВАНИЕ ==================


// Клавиатура редактирования
func getEditKeyboard() *maxbot.Keyboard {
	kb := &maxbot.Keyboard{}

	kb.AddRow().
		AddCallback("📝 Имя", schemes.DEFAULT, ("edit_name_profile")).
		AddCallback("⚧ Пол", schemes.DEFAULT, ("edit_gender_profile"))

	kb.AddRow().
		AddCallback("🏙 Город", schemes.DEFAULT, ("edit_city_profile")).
        AddCallback("📱 Телефон", schemes.DEFAULT, ("edit_phone_profile"))
	kb.AddRow().
		AddCallback("📸 Загрузить/Заменить фото профиля", schemes.DEFAULT, ("edit_photo_profile")).
		AddCallback("🗑 Удалить фото", schemes.DEFAULT, ("delete_photo_profile"))

	kb.AddRow().
		AddCallback("👍 Готово", schemes.DEFAULT, ("edit_done_profile"))

	return kb
}

// Клавиатура редактирования объекта
func objEditKeyboard(obj *Object) *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    // Определяем тип объекта
    objType := "kvartira"
    switch obj.Category {
    case "kvartira":
        objType = "kvartira"
    case "house":
        objType = "house"
    case "garage":
        objType = "garage"
    case "land":
        objType = "land"
    case "commercial":
        objType = "commercial"
    default:
        //fmt.Println("❌ UNKNOWN CATEGORY:", obj.Category)
    }

    editableFields := map[string][]string{
        "kvartira": {
            "obj_city", "obj_street", "obj_house", "obj_apartment",
            "obj_rooms", "obj_area_total", "obj_area_kitchen", "obj_area_living",
            "obj_floor", "obj_floors_total", "obj_rooms_type", "obj_bathroom",
            "obj_balcony", "obj_windows", "obj_repair", "obj_sale_type",
            "obj_house_type", "obj_year_built", "obj_security",
            "obj_description", "obj_price", "obj_photo",
        },
        "house": {
            "obj_city", "obj_street", "obj_house",
            "obj_land_area", "obj_area_total", "obj_rooms", "obj_area_kitchen", "obj_area_living",
            "obj_floors_total", "obj_house_type", "obj_year_built", "obj_security",
            "obj_description", "obj_price", "obj_photo",
        },
        "garage": {
            "obj_city", "obj_street", "obj_garage_type", "obj_area_total",
            "obj_security", "obj_description", "obj_price", "obj_photo",
        },
        "land": {
            "obj_city", "obj_street", "obj_land_area",
            "obj_security", "obj_description", "obj_price", "obj_photo",
        },
        "commercial": {
            "obj_city", "obj_street", "obj_house", "obj_apartment",
            "obj_rooms", "obj_area_total", "obj_area_kitchen", "obj_floor",
            "obj_floors_total", "obj_rooms_type", "obj_bathroom",
            "obj_balcony", "obj_windows", "obj_repair", "obj_sale_type",
            "obj_house_type", "obj_year_built", "obj_security",
            "obj_description", "obj_price", "obj_photo",
        },
    }

    fields, ok := editableFields[objType]
    if !ok {
        //fmt.Println("❌ ERROR: fields не найден для objType =", objType)
        return kb
    }

    // helper
    str := func(s string) string {
        if s == "" {
            return "—"
        }
        return s
    }

    //var row *maxbot.KeyboardRow
    //count := 0

    for _, field := range fields {

        var text, payload string

        switch field {

        case "obj_city":
            text = fmt.Sprintf("Город 🏙 %s", str(obj.City))
            payload = "edit_city_obj"

        case "obj_street":
            text = fmt.Sprintf("Улица 🏠 %s", str(obj.Street))
            payload = "edit_street_obj"

        case "obj_house":
            text = fmt.Sprintf("№ дома 🏢 %s", str(obj.House))
            payload = "edit_house_obj"

        case "obj_apartment":
            text = fmt.Sprintf("№ квартиры 🚪 %s", str(obj.Apartment))
            payload = "edit_apartment_obj"

        case "obj_rooms":
            text = fmt.Sprintf("Комнат 🛏 %d", obj.Rooms)
            payload = "edit_rooms_obj"

        case "obj_area_total":
            text = fmt.Sprintf("Общая площадь 📐 %.1f м²", obj.AreaTotal)
            payload = "edit_area_total_obj"

        case "obj_area_kitchen":
            text = fmt.Sprintf("Площадь кухни 🍳 %.1f м²", obj.AreaKitchen)
            payload = "edit_area_kitchen_obj"

        case "obj_area_living":
            text = fmt.Sprintf("Жилая площадь 🛋 %.1f м²", obj.AreaLiving)
            payload = "edit_area_living_obj"

        case "obj_floor":
            text = fmt.Sprintf("Этаж 🏢 %d", obj.Floor)
            payload = "edit_floor_obj"

        case "obj_floors_total":
            text = fmt.Sprintf("Этажей 🏗 %d", obj.FloorsTotal)
            payload = "edit_floors_total_obj"

		case "obj_rooms_type":
			text = fmt.Sprintf("Комнаты 🚪 %s", formatRoomType(obj.RoomType))
			payload = "edit_room_type_obj"

        case "obj_bathroom":
            text = fmt.Sprintf("Санузел 🚿 %s", formatBathroomType(obj.Bathroom))
            payload = "edit_bathroom_obj"

        case "obj_balcony":
            text = fmt.Sprintf("Балкон 🌇 %s", formatBalconyType(obj.Balcony))
            payload = "edit_balcony_obj"

        case "obj_windows":
            text = fmt.Sprintf("Окна 🪟 %s", formatWindowsType(obj.Windows))
            payload = "edit_windows_obj"

        case "obj_repair":
            text = fmt.Sprintf("Ремонт 🔧 %s", formatRepairType(obj.Repair))
            payload = "edit_repair_obj"

        case "obj_sale_type":
            text = fmt.Sprintf("Тип продажи 💼 %s", formatSaleType(obj.SaleType))
            payload = "edit_sale_type_obj"

        case "obj_house_type":
            text = fmt.Sprintf("Тип дома 🏗 %s", formatHouseType(obj.HouseType))
            payload = "edit_house_type_obj"

        case "obj_year_built":
            text = fmt.Sprintf("Год постройки 📅 %d год", obj.YearBuilt)
            payload = "edit_year_obj"

		case "obj_security":
			if obj.Security == "yes" {
				text = "Охрана 🛡 Есть"
			} else {
				text = "Охрана 🛡 Нет"
			}
			payload = "edit_security_obj"

        case "obj_land_area":
            text = fmt.Sprintf("Площадь участка 🌿 %.1f сот.", obj.LandArea)
            payload = "edit_land_area_obj"

        case "obj_garage_type":
            text = fmt.Sprintf("Гараж 🏠 %s", str(obj.GarageType))
            payload = "edit_garage_type_obj"

		case "obj_description":
			text = "📝 Описание"  // просто название, без данных из obj.Description
			payload = "edit_description_obj"

		case "obj_price":
			text = fmt.Sprintf("Цена 💰 %s ₽", formatPrice(obj.Price))
			payload = "edit_price_obj"

        case "obj_photo":
            text = fmt.Sprintf("📸 %d фото", len(obj.Photos))
            payload = "edit_photos_obj"

        default:
            continue
        }

        kb.AddRow().AddCallback(text, schemes.DEFAULT, payload)
    }

    kb.AddRow().AddCallback("👍 Готово", schemes.POSITIVE, "edit_done_obj")

    return kb
}


func formatBathroomType(t string) string {
    switch t {
    case "combined":
        return "Совмещённый"
    case "separate":
        return "Раздельный"
    default:
        return t
    }
}



func formatRepairType(t string) string {
    switch t {
    case "bad":
        return "Требует ремонта"
    case "cosmetic":
        return "Косметический"
    case "capital":
        return "Капитальный"
    case "euro":
        return "Евроремонт"
    case "design":
        return "Дизайнерский"
    default:
        return t
    }
}

func formatBalconyType(t string) string {
    switch t {
    case "none":
        return "Нет"
    case "yes":
        return "Балкон имеется"
    case "loggia":
        return "Лоджия"
    default:
        return t
    }
}

func formatWindowsType(t string) string {
    switch t {
    case "street":
        return "На улицу"
    case "yard":
        return "Во двор"
    default:
        return t
    }
}



func showEditKeyboard(ctx context.Context, api *maxbot.Api, chatID int64, obj *Object) {

	kb := objEditKeyboard(obj)

	categoryRu := map[string]string{
		"kvartira":   "Квартира",
		"house":      "Дом",
		"garage":     "Гараж",
		"land":       "Участок",
		"commercial": "Коммерция",
	}

	cat := categoryRu[obj.Category]
	if cat == "" {
		cat = obj.Category
	}

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText("🔧 Редактирование: " + cat).
		AddKeyboard(kb)

	api.Messages.Send(ctx, msg)
}










// ================== CALLBACK КНОПОК ==================
// ========================================================
// handleCallback — обработка кнопок
// ========================================================
func handleCallback(ctx context.Context, api *maxbot.Api, upd *schemes.MessageCallbackUpdate) {
    chatID := upd.Message.Recipient.ChatId
    payload := upd.Callback.Payload

    // =========================
    // 🔥 INIT STATE
    // =========================
    state, ok := users[chatID]
    if !ok {
        state = &UserState{ChatID: chatID}
        users[chatID] = state
    }

    //fmt.Println("[CALLBACK]", chatID, payload, "STEP:", state.Step)

    // =========================
    // 🔥 1. РЕДАКТИРОВАНИЕ (ПЕРВОЕ!)
    // =========================
	// 🔹 Редактирование анкеты по кнопке
	// ---- Город ----
	if payload == "edit_city_profile" {
	    //fmt.Println("[EDIT] Начало редактирования анкеты")
		state.Step = "edit_city_profile"       // 🔥 КРИТИЧНО
        state.CityContext = "cityeditprofile"
		processProfileCreationEdit(ctx, api, chatID, state, "", nil, payload)
		return
	}

	// 🔹 Редактирование объекта по кнопке
	if payload == "obj_edit" {
		//fmt.Println("[EDIT] Начало редактирования объекта")
		obj := getObjectByID(state.CurrentObjectID)
		if obj == nil {
			//fmt.Println("[ERROR] объект не найден для редактирования")
			return
		}
		showEditKeyboard(ctx, api, chatID, obj)
		return
	}


	
	// 🔥 РЕДАКТИРОВАНИЕ ОБЪЕКТА (ТОЛЬКО edit_*_obj)
	if state.CurrentObjectID != 0 &&
	   (strings.HasPrefix(payload, "edit_") && strings.HasSuffix(payload, "_obj") ||

		strings.HasPrefix(payload, "room_type_") ||
		strings.HasPrefix(payload, "bathroom_") ||
		strings.HasPrefix(payload, "balcony_") ||
		strings.HasPrefix(payload, "windows_") ||
		strings.HasPrefix(payload, "repair_") ||
		strings.HasPrefix(payload, "sale_type_") ||
		strings.HasPrefix(payload, "house_type_") ||
		strings.HasPrefix(payload, "garage_type_") ||
		strings.HasPrefix(payload, "security_")) {

		//fmt.Println("[DEBUG] -> handleEditCallback:", payload)
		handleEditCallback(ctx, api, chatID, payload)
		return
	}

    // =========================
    // 🔥 2. ОБЪЕКТЫ (твоя логика)
    // =========================
    if handleCallbackStep(ctx, api, chatID, payload, state) {
        return
    }

    // =========================
    // 👤 4. ПРОФИЛЬ
    // =========================
    switch payload {

    case "start_profile":
        state.Step = "waiting_name"
        sendMessage(ctx, api, chatID, "Давай создадим анкету.\nКак тебя зовут?")
        //processProfileCreationEdit()
		return

    case "edit_name_profile":
        state.Step = "edit_name_profile"
        sendMessage(ctx, api, chatID, "Введите имя:")
        return

    case "edit_gender_profile":
        state.Step = "edit_gender_profile"
        genderKeyboard(api, chatID, "Выберите пол:")
        return

	case "gender_m", "gender_f":
		// нормальное значение
		if payload == "gender_m" {
			state.Gender = "М"
		} else {
			state.Gender = "Ж"
		}
		// 👇 ЕСЛИ РЕДАКТИРОВАНИЕ
		if state.Step == "edit_gender_profile" {
			saveProfileField(chatID, "gender", state.Gender)
			state.Step = ""
			keyboard := getEditKeyboard()
			showUserProfile(ctx, api, chatID, keyboard)
			return
		}
		// 👇 ЕСЛИ СОЗДАНИЕ АНКЕТЫ
		state.Step = "waiting_city"
		state.CityContext = "cityprofile"
		sendMessage(ctx, api, chatID, "Введите первые буквы города:")
		return



	
    case "edit_phone_profile":
        state.Step = "edit_phone_profile"
        sendMessage(ctx, api, chatID, "📱 Введите новый номер телефона:")
        return


    case "edit_max_profile":
        state.Step = "edit_max_profile"
        sendMessage(ctx, api, chatID, "🔗 Введите новый MAX:")
        return




    case "edit_photo_profile":
        state.Step = "edit_photo_profile"
        sendMessage(ctx, api, chatID, "📸 Отправьте новое фото:")
        return

    case "delete_photo_profile":
        saveProfileField(chatID, "photo_url", "")
        state.PhotoURL = ""
        sendMessage(ctx, api, chatID, "🗑 Фото удалено")
        showUserProfile(ctx, api, chatID, getEditKeyboard())
        return

	case "anketa", "edit_done_profile":

		profile, err := loadProfileFromDB(chatID)
		if err != nil || profile == nil {
			sendMessage(ctx, api, chatID, "❌ Ошибка профиля")
			return
		}

		var keyboard *maxbot.Keyboard

		// владелец
		if chatID == state.ChatID {
			keyboard = sendProfileMenu(profile)
		} else {
			// гость
			keyboard = sendProfileMenuGosti(profile)
		}

		showUserProfile(ctx, api, chatID, keyboard)
		return

    case "edit_profile":
        showUserProfile(ctx, api, chatID, getEditKeyboard())
        return

    case "back_to_menu", "main_menu":
        sendMainMenu(ctx, api, chatID)
        return
    }


	if payload == "filter_city" {
		state.IsEditing = true
		state.EditField = "city"
		state.Step = "filter_city"
		state.CityContext = "filtercity"
		sendMessage(ctx, api, chatID, "Введите первые буквы города:")
		return 
	}

	if payload == "filter_null" {
		saveProfileField(chatID, "filter_city", "")
		saveProfileField(chatID, "filter_region", "")
		state.Step = "main_menu"
		main_menu(ctx, api, chatID, state)
		return
	}






    // =========================
    // 🔥 3. FSM (шаги создания)
    // =========================
    if processStep(ctx, api, chatID, "", payload) {
        return
    }







    // =========================
    // 🏠 5. ГЛАВНОЕ МЕНЮ
    // =========================
    if isMainMenuAction(payload) {
        handleMainMenuAction(ctx, api, chatID, payload)
        return
    }


    // =========================
    // 📊 6. АДМИН ПАНЕЛЬ
    // =========================
	if payload == "admin_panel" {
		if chatID != ADMIN_ID {
			sendMessage(ctx, api, chatID, "❌ Нет доступа")
			return
		}

		showAdmin(ctx, api, chatID)
		return 
	}

	if payload == "admin_refresh" {
		if chatID != ADMIN_ID {
			sendMessage(ctx, api, chatID, "❌ Нет доступа")
			return
		}

		showAdmin(ctx, api, chatID)
		return
	}
	
	
    // =========================
    // 📊 7. ОПЛАТА
    // =========================
	
	
	if payload == "balance_add" {
	    sendMessage(ctx, api, chatID, "💳 Введите сумму пополнения (минимум 100 ₽)")
	    state.Step = "balance_input"
	    return 
    }

	if payload == "show_offer" {
		msg := maxbot.NewMessage().
			SetChat(chatID).
			SetText(OFFER_TEXT). // OFFER_TEXT нужно объявить как const или var
			AddKeyboard(balance_offer_keyboard()) // функция возвращает *maxbot.Keyboard
		api.Messages.Send(context.Background(), msg)
		return
	}
	
	if payload == "offer_accept" {

		msg := maxbot.NewMessage().
			SetChat(chatID).
			SetText("💎 Пополните баланс для размещения объявления").
			AddKeyboard(getBalanceKeyboard())

		api.Messages.Send(ctx, msg)
		return
	}

	if payload == "offer_decline" {
		state, ok := users[chatID]
		if !ok || state == nil {
			state = &UserState{ChatID: chatID}
			users[chatID] = state
		}
		msg := maxbot.NewMessage().
			SetChat(chatID).
			SetText("❌ Вы не приняли условия оферты.\nРазмещение объявления недоступны.")
		api.Messages.Send(ctx, msg)
		main_menu(ctx, api, chatID, state)
		return
	}
	
	if payload == "balance_menu" {
		showBalance(ctx, api, chatID)
		return
	}

} //конец колбеков

//показывает баланс
func showBalance(ctx context.Context, api *maxbot.Api, chatID int64) {

	var balance int

	err := db.QueryRow(`
		SELECT balance 
		FROM users 
		WHERE user_id=?`,
		chatID,
	).Scan(&balance)

	if err != nil {
		sendMessage(ctx, api, chatID, "❌ Ошибка получения баланса")
		return
	}

	text := fmt.Sprintf(
		"💰 <b>Ваш баланс:</b> %d ₽\n\n"+
			"📦 Стоимость размещения:\n"+
			"• 1 объявление — 100 ₽",
			
		balance,
	)

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetFormat("html").
		SetText(text).
		AddKeyboard(getBalanceKeyboard())

	api.Messages.Send(ctx, msg)
}

//============Клавиатуры
//клавиатура обьекта

func getObjectMainKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("✏️ Редактировать", schemes.DEFAULT, "obj_edit")

    kb.AddRow().
        AddCallback("🗑 Удалить", schemes.NEGATIVE, "obj_delete")

    kb.AddRow().
        AddCallback("👍 Готово", schemes.DEFAULT, "back_to_menu")

    return kb
}

func getDeleteConfirmKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("✅ Да, удалить", schemes.NEGATIVE, "obj_delete_confirm").
        AddCallback("❌ Нет", schemes.DEFAULT, "obj_delete_cancel")

    return kb
}



func getPublicObjectKeyboard(ownerID int64) *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("✉️ Связаться с продавцом", schemes.DEFAULT, fmt.Sprintf("contact_owner_%d", ownerID))

    kb.AddRow().
        AddCallback("⬅️ Назад", schemes.DEFAULT, "back_to_list")

    return kb
}


// Клавиатура для создания нового объекта
func createObjectMenu(action string) *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}
    kb.AddRow().
        AddCallback("📦 Создать объект", schemes.DEFAULT, "create_object_"+action).
        AddCallback("⬅️ Назад", schemes.DEFAULT, "back_to_menu")
    return kb
}



func objectOwnerMenu() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}
    kb.AddRow().
        AddCallback("✏️ Редактировать", schemes.DEFAULT, "edit_object").
        AddCallback("🗑 Удалить", schemes.DEFAULT, "delete_object")
    kb.AddRow().
        AddCallback("⬅️ Назад", schemes.DEFAULT, "back_to_menu")
    return kb
}


func objectGuestMenu() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}
    kb.AddRow().
        AddCallback("📞 Показать контакты", schemes.DEFAULT, "show_contacts")
    kb.AddRow().
        AddCallback("⬅️ Назад", schemes.DEFAULT, "back_to_menu")
    return kb
}
























//==================== Обработчик главного меню =====================

// Профиль объекта Карточка объекта
func showObject(ctx context.Context, api *maxbot.Api, chatID int64, obj *Object, keyboard *maxbot.Keyboard) {
	msg := maxbot.NewMessage().SetChat(chatID).SetFormat("html")
    



	// ===== 📸 Фото =====
	if len(obj.Photos) > 0 {
		photos := map[string]schemes.PhotoToken{}
		for i, token := range obj.Photos {
			photos[fmt.Sprintf("%d", i)] = schemes.PhotoToken{Token: token}
		}
		msg.AddPhoto(&schemes.PhotoTokens{Photos: photos})
	}

	var parts []string

	// ===== 🏷 Заголовок =====
	titleParts := []string{}
	if obj.Category == "kvartira" && obj.Rooms > 0 && obj.AreaTotal > 0 {
		titleParts = append(titleParts, fmt.Sprintf("%d-к. квартира, %.0f м²", obj.Rooms, obj.AreaTotal))
	} else if obj.Category == "house" && obj.AreaTotal > 0 {
		titleParts = append(titleParts, fmt.Sprintf("🏠 Дом, %.0f м²", obj.AreaTotal))
	} else if obj.Category == "garage" {
		titleParts = append(titleParts, "🚗 Гараж")
	} else if obj.Category == "land" && obj.LandArea > 0 {
		titleParts = append(titleParts, fmt.Sprintf("🌿 Участок %.1f сот.", obj.LandArea))
	}

	if obj.Price > 0 {
		titleParts = append(titleParts, fmt.Sprintf("💰 %s ₽", formatPrice(obj.Price)))
	}

	if len(titleParts) > 0 {
		parts = append(parts, strings.Join(titleParts, ", "))
	}

	// ===== 📍 Адрес =====
	var address []string
	if obj.Region != "" || obj.City != "" {
		address = append(address, strings.TrimSpace(obj.Region+" "+obj.City))
	}
	if obj.Street != "" || obj.House != "" {
		address = append(address, strings.TrimSpace(fmt.Sprintf("%s %s", obj.Street, obj.House)))
	}
	if obj.Apartment != "" {
		address = append(address, "кв. "+obj.Apartment)
	}
	if len(address) > 0 {
		parts = append(parts, "📍 Адрес: "+strings.Join(address, ", "))
	}

	// ===== 📋 Основные параметры =====
	var params []string

	switch obj.Category {
	
	case "kvartira":
		if obj.Rooms > 0 {
			params = append(params, fmt.Sprintf("Комнат: %d", obj.Rooms))
		}
		if obj.AreaTotal > 0 {
			params = append(params, fmt.Sprintf("Общая площадь: %.0f м²", obj.AreaTotal))
		}

	case "house":
		if obj.Rooms > 0 {
			params = append(params, fmt.Sprintf("Комнат: %d", obj.Rooms))
		}
		if obj.AreaTotal > 0 {
			params = append(params, fmt.Sprintf("Дом: %.0f м²", obj.AreaTotal))
		}
		if obj.LandArea > 0 {
			params = append(params, fmt.Sprintf("Участок: %.1f сот.", obj.LandArea))
		}
	
	
		
	case "garage":
		if obj.GarageType != "" {
			params = append(params, "Тип гаража: "+formatGarageType(obj.GarageType))
		}
	case "land":
		if obj.LandArea > 0 {
			params = append(params, fmt.Sprintf("Площадь участка: %.1f сот.", obj.LandArea))
		}
	}

	// ===== 🧠 Общие параметры =====
	if rt := formatRoomType(obj.RoomType); rt != "" {
		params = append(params, "Тип комнат: "+rt)
	}
	if b := formatBathroom(obj.Bathroom); b != "" {
		params = append(params, "Санузел: "+b)
	}
	if bl := formatBalconyType(obj.Balcony); bl != "" {
	params = append(params, "Балкон: "+bl)
    }
	if w := formatWindows(obj.Windows); w != "" {
		params = append(params, "Окна: "+w)
	}
	if r := formatRepair(obj.Repair); r != "" {
		params = append(params, "Ремонт: "+r)
	}
	if s := formatSaleType(obj.SaleType); s != "" {
		params = append(params, "Продажа: "+s)
	}
	if sec := formatSecurity(obj.Security); sec != "" {
		params = append(params, "Охрана: "+sec)
	}

	if len(params) > 0 {
		parts = append(parts, "<b>📋 Параметры:</b>\n"+strings.Join(params, "\n"))
	}

	// ===== 🏢 О доме =====
	var house []string
	if ht := formatHouseType(obj.HouseType); ht != "" {
		house = append(house, "Тип дома: "+ht)
	}
	if obj.YearBuilt > 0 {
		house = append(house, fmt.Sprintf("Год постройки: %d", obj.YearBuilt))
	}
	if len(house) > 0 {
		parts = append(parts, "<b>🏢 О доме:</b>\n"+strings.Join(house, "\n"))
	}

	// ===== 📝 Описание =====
	if obj.Description != "" {
		parts = append(parts, "<b>📝 Описание:</b>\n"+obj.Description)
	}

	// ===== Сборка =====
	text := strings.Join(parts, "\n\n")
	msg.SetText(text)

	if keyboard != nil {
		msg.AddKeyboard(keyboard)
	}

	api.Messages.Send(ctx, msg)
}



///форматы для показа
func formatRoomType(rt string) string {
    switch rt {
    case "isolated":
        return "Изолированные"
    case "shared":
        return "Смежные"
    case "walk":
        return "Проходные"
    default:
        return rt
    }
}

func formatBathroom(v string) string {
    switch v {
    case "combined":
        return "Совмещённый"
    case "separate":
        return "Раздельный"
    }
    return v
}

func formatWindows(v string) string {
    switch v {
    case "street":
        return "На улицу"
    case "yard":
        return "Во двор"
    }
    return v
}

func formatRepair(v string) string {
    switch v {
    case "bad":
        return "Требует ремонта"
    case "cosmetic":
        return "Косметический"
    case "capital":
        return "Капитальный"
    case "euro":
        return "Евроремонт"
    case "design":
        return "Дизайнерский"
    }
    return v
}

func formatSaleType(v string) string {
    switch v {
    case "free":
        return "Свободная"
    case "auction":
        return "Аукцион"
    case "mortgage":
        return "Ипотека"
    }
    return v
}

func formatHouseType(v string) string {
    switch v {
    case "panel":
        return "Панельный"
    case "brick":
        return "Кирпичный"
    case "monolith":
        return "Монолитный"
    case "block":
        return "Блочный"
    case "wood":
        return "Деревянный"
    }
    return v
}









func stateToObject(state *UserState) *Object {
    // описание
    desc := ""
    if state.ObjDescription != nil {
        desc = *state.ObjDescription
    }

    return &Object{
        OwnerID:   state.ChatID,

        Action:    state.ObjAction,
        Category:  state.ObjCategory,

        City:      state.City,
        Region:    state.Region,
        Street:    state.ObjStreet,
        House:     state.ObjHouseNumber,
        Apartment: state.ObjApartmentNumber,

        Rooms:        state.ObjRooms,
        AreaTotal:    state.ObjAreaTotal,
        AreaKitchen:  state.ObjAreaKitchen,
        AreaLiving:   state.ObjAreaLiving,

        Floor:        state.ObjFloor,
        FloorsTotal:  state.ObjFloorsTotal,

        HouseType:    state.ObjHouseType,
        YearBuilt:    state.ObjYearBuilt,

        SaleType:     state.ObjSaleType,
        Repair:       state.ObjRepair,
        Bathroom:     state.ObjBathroom,
        Balcony:      state.ObjBalcony,
        Windows:      state.ObjWindows,
        RoomType:     state.ObjRoomType,

        Price:        int(state.ObjPrice),

        Security:     state.ObjSecurity,
        LandArea:     state.ObjLandArea, // уже float64, конвертация не нужна

        Description:  desc,

        Photos:       state.ObjPhotos,
    }
}




//формат для полязователя
func formatCategory(cat string) string {
    switch cat {
    case "kvartira":
        return "квартиры"
    case "house":
        return "дома"
    case "garage":
        return "гаража"
    case "land":
        return "участка"
    case "commercial":
        return "коммерческой недвижимости"
    }
    return cat
}


func formatAction(action string) string {
    switch action {
    case "sell":
        return "продажи"
    case "rent_out":
        return "сдачи"
    case "buy":
        return "покупки"
    case "rent_in":
        return "аренды"
    }
    return action
}




//==================== Обработчик главного меню =====================
func handleMainMenuAction(ctx context.Context, api *maxbot.Api, chatID int64, payload string) {
    state := users[chatID]

    // ================= ОБРАБОТКА КНОПКИ КАТЕГОРИИ =================
    var action, category string
    switch {
    case strings.HasPrefix(payload, "rent_out_"):
        action = "rent_out"
        category = strings.TrimPrefix(payload, "rent_out_")
    case strings.HasPrefix(payload, "rent_in_"):
        action = "rent_in"
        category = strings.TrimPrefix(payload, "rent_in_")
    case strings.HasPrefix(payload, "sell_"):
        action = "sell"
        category = strings.TrimPrefix(payload, "sell_")
    case strings.HasPrefix(payload, "buy_"):
        action = "buy"
        category = strings.TrimPrefix(payload, "buy_")
    default:
        sendMessage(ctx, api, chatID, "Неизвестная команда")
        return
    }

    // Нормализуем категорию
    category = normalizeCategory(category)
    state.ObjAction = action
    state.ObjCategory = category

    //fmt.Println("🔥 ACTION:", action, "CATEGORY:", category)
    //fmt.Println("💾 SAVE TO STATE:", state.ObjAction, state.ObjCategory)

	// ================= ЛОГИКА ДЛЯ SELL И RENT_OUT =================
	if action == "sell" || action == "rent_out" {
		showUserObjectsList(ctx, api, chatID, state)
		return
	}
    // ================= ЛОГИКА ДЛЯ BUY И RENT_IN =================
    //fmt.Println("🔍 QUERY:", action, category)

    if action == "buy" {
        handlePublicObjects(ctx, api, chatID, action, category, state.FilterCity, state.FilterRegion)
        return
    }

    if action == "rent_in" {
        handlePublicObjects(ctx, api, chatID, action, category, state.FilterCity, state.FilterRegion)
        return
    }
}

//показываем объект
func showUserObjectsList(ctx context.Context, api *maxbot.Api, chatID int64, state *UserState) {

	userObjs, err := loadUserObjects(chatID, state.ObjAction, state.ObjCategory)
	if err != nil {
		sendMessage(ctx, api, chatID, "Ошибка загрузки объектов 😢")
		return
	}

	kb := &maxbot.Keyboard{}

	// 📭 если пусто
	if len(userObjs) == 0 {
		sendMessageWithKeyboard(
			ctx, api, chatID,
			"У вас пока нет объектов",
			createObjectMenu(state.ObjAction),
		)
		return
	}

	// 📦 список объектов
	for _, obj := range userObjs {

		payload := fmt.Sprintf("open_object_%d", obj.ID)

		var text string

		switch obj.Category {

		case "land":
			text = fmt.Sprintf("🌿 Участок • %.1f сот. • %s ₽",
				obj.LandArea, formatPrice(obj.Price))

		case "garage":
			text = fmt.Sprintf("🚗 Гараж • %.0f м² • %s ₽",
				obj.AreaTotal, formatPrice(obj.Price))

		case "kvartira":
			text = fmt.Sprintf("🏢 %d-к • %.0f м² • %s ₽",
				obj.Rooms, obj.AreaTotal, formatPrice(obj.Price))

		case "house":
			text = fmt.Sprintf("🏠 %d-к • %.0f м² • %s ₽",
				obj.Rooms, obj.AreaTotal, formatPrice(obj.Price))

		default:
			text = fmt.Sprintf("%s • %s ₽",
				formatCategoryObj(obj.Category),
				formatPrice(obj.Price))
		}

		kb.AddRow().AddCallback(text, schemes.DEFAULT, payload)
	}




	// 🔥 ВОТ ЗДЕСЬ ПРОСТО ДОБАВЛЯЕМ КНОПКИ
	var balance int

	err = db.QueryRow(`
		SELECT balance 
		FROM users 
		WHERE user_id=?`,
		chatID,
	).Scan(&balance)

	if err != nil {
		balance = 0
	}

	balanceText := fmt.Sprintf("Баланс 💰 %d ₽", balance)
	kb.AddRow().
		AddCallback("📦 Создать объект", schemes.POSITIVE, "create_object_"+state.ObjAction).
		AddCallback(balanceText, schemes.POSITIVE, "balance_menu")
		
	kb.AddRow().
		AddCallback("⬅️ Назад", schemes.DEFAULT, "main_menu")

	sendMessageWithKeyboard(ctx, api, chatID, "Выберите объект:", kb)
}


func formatCategoryObj(cat string) string {
    cat = strings.ToLower(strings.TrimSpace(cat)) // 🔥 ВАЖНО

    switch cat {
    case "kvartira":
        return "🏢 Квартира"
    case "house":
        return "🏠 Дом"
    case "garage":
        return "🚗 Гараж"
    case "land":
        return "🌿 Участок"
    case "commercial":
        return "🏬 Коммерция"
    default:
        return "📦 " + cat // чтобы видеть что пришло
    }
}

func formatPrice(price int) string {
    s := strconv.Itoa(price)
    n := len(s)

    if n <= 3 {
        return s
    }

    var result []byte
    for i, c := range s {
        if (n-i)%3 == 0 && i != 0 {
            result = append(result, ' ')
        }
        result = append(result, byte(c))
    }

    return string(result)
}






// normalizeCategory для латиницы
func normalizeCategory(cat string) string {
    switch cat {
    case "квартира":
        return "kvartira"
    case "дом":
        return "house"
    case "гараж":
        return "garage"
    case "садовый_участок":
        return "land"
    case "коммерческая_недвижимость":
        return "commercial"
    }
    return cat
}



// Клавиатура со списком объектов пользователя
func userObjectsMenu(objects []*Object) *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}
    for _, obj := range objects {
        title := fmt.Sprintf("%s, %d м², %d/%d эт.", obj.Category, obj.AreaTotal, obj.Floor, obj.FloorsTotal)

        payload := fmt.Sprintf("open_object_%d", obj.ID) // ← ВОТ ЭТО

        kb.AddRow().AddCallback(title, schemes.DEFAULT, payload)
    }
    kb.AddRow().AddCallback("⬅️ Назад", schemes.DEFAULT, "back_to_menu")
    return kb
}






func isMainMenuAction(payload string) bool {
    return strings.HasPrefix(payload, "buy_") ||
           strings.HasPrefix(payload, "sell_") ||
           strings.HasPrefix(payload, "rent_out_") ||
           strings.HasPrefix(payload, "rent_in_")
}





// ===================== Вспомогательная функция =====================
func sendMessageWithKeyboard(ctx context.Context, api *maxbot.Api, chatID int64, text string, keyboard *maxbot.Keyboard) {
    msg := maxbot.NewMessage().
        SetChat(chatID).
        SetText(text)

    if keyboard != nil {
        msg.AddKeyboard(keyboard)
    }

    api.Messages.Send(ctx, msg)
}







// ================== ПЕРЕВОД ACTION ==================
func reverseAction(action string) string {
	switch action {
	case "buy":
		return "sell"
	case "sell":
		return "buy"
	case "rent_in":
		return "rent_out"
	case "rent_out":
		return "rent_in"
	default:
		return action
	}
}



func handlePublicObjects(
	ctx context.Context,
	api *maxbot.Api,
	chatID int64,
	action, category,
	cityFilter, regionFilter string,
) {

// ================== ЗАГРУЗКА ФИЛЬТРА ==================
profile, _ := loadProfileFromDB(chatID)
if profile != nil {
    cityFilter = profile.FilterCity
    regionFilter = profile.FilterRegion
}

// 🔥 ОБЯЗАТЕЛЬНО
action = reverseAction(action)


	cityFilter = strings.TrimSpace(cityFilter)
    regionFilter = strings.TrimSpace(regionFilter)

	query := `
        SELECT id, owner_id, category, rooms, area_total, price, city, region, land_area
        FROM objects
        WHERE action = ? AND category = ?
    `

	args := []any{action, category}
	


	// ================== ЛОГИ ВХОДА ==================

	//fmt.Println("🔥 ACTION:", action)
	//fmt.Println("🔥 CATEGORY:", category)
	//fmt.Println("🔥 CITY FILTER:", cityFilter)
	//fmt.Println("🔥 REGION FILTER:", regionFilter)

	// ================== ФИЛЬТР ГОРОДА ==================
	if cityFilter != "" {
		query += " AND city LIKE ?"
		args = append(args, "%"+cityFilter+"%")
	}

	// ================== ФИЛЬТР РЕГИОНА ==================
	if regionFilter != "" {
		query += " AND region LIKE ?"
		args = append(args, "%"+regionFilter+"%")
	}

	// ================== СОРТИРОВКА ==================
	query += " ORDER BY id DESC LIMIT 20"

	// ================== ДИАГНОСТИКА ==================
	//fmt.Println("🔍 FINAL QUERY:", query)
	//fmt.Println("🔍 ARGS:", args)

	rows, err := db.Query(query, args...)
	if err != nil {
		//fmt.Println("❌ SQL ERROR:", err)
		sendMessage(ctx, api, chatID, "Ошибка загрузки объектов 😢")
		return
	}
	defer rows.Close()

	kb := &maxbot.Keyboard{}
	count := 0

	for rows.Next() {

		var id int
		var ownerID int64
		var cat string
		var rooms int
		var area float64
		var price int
		var city string
		var region string
		var landArea float64

		err := rows.Scan(
			&id,
			&ownerID,
			&cat,
			&rooms,
			&area,
			&price,
			&city,
			&region,
			&landArea,
		)
		//fmt.Println("DB CITY:", city)
		//fmt.Println("DB REGION:", region)
		if err != nil {
			//fmt.Println("❌ SCAN ERROR:", err)
			continue
		}

		// ================== ЛОГ КАЖДОЙ СТРОКИ ==================
		//fmt.Println("📦 OBJECT:", id, cat, city, region, "land:", landArea)

		// ================== СКРЫТИЕ СВОИХ (по желанию) ==================
		if ownerID == chatID {
		     continue
		}

		// ================== ТЕКСТ КНОПКИ ==================
		var text string

		switch cat {

		case "land":
			text = fmt.Sprintf(
				"🌿 Участок • %.1f сот. • %s ₽",
				landArea,
				formatPrice(price),
			)

		case "garage":
			text = fmt.Sprintf(
				"🚗 Гараж • %.0f м² • %s ₽",
				area,
				formatPrice(price),
			)

		case "kvartira":
			text = fmt.Sprintf(
				"🏢 %d-к • %.0f м² • %s ₽",
				rooms,
				area,
				formatPrice(price),
			)

		case "house":
			text = fmt.Sprintf(
				"🏠 %d-к • %.0f м² • %s ₽",
				rooms,
				area,
				formatPrice(price),
			)

		default:
			text = fmt.Sprintf(
				"%s • %s ₽",
				formatCategoryObj(cat),
				formatPrice(price),
			)
		}

		// ================== ЛОКАЦИЯ ==================
		if city != "" {
			text += " • " + city
		}

		if region != "" {
			text += " (" + region + ")"
		}

		// ================== КНОПКА ==================
		payload := fmt.Sprintf("open_object_%d", id)

		kb.AddRow().AddCallback(text, schemes.DEFAULT, payload)

		count++
	}

	// ================== ПУСТОЙ РЕЗУЛЬТАТ ==================
	if count == 0 {
		//fmt.Println("⚠️ NO OBJECTS FOUND")
		sendMessage(ctx, api, chatID, "Пока нет объявлений по вашему фильтру 😢")
		return
	}

	// ================== НАЗАД ==================
	kb.AddRow().AddCallback("⬅️ Назад", schemes.DEFAULT, "main_menu")

	// ================== ЗАГОЛОВОК ==================
	actionTitle := map[string]string{
		"buy":      "Продать",
		"rent_in":  "Сдать",
		"sell":     "Купить",
		"rent_out": "Снять",
	}

	header := fmt.Sprintf(
		"%s %s.\nДоступные объявления:",
		actionTitle[action],
		formatCategoryObj(category),
	)

	sendMessageWithKeyboard(ctx, api, chatID, header, kb)


}






// ================== ОБРАБОТКА СОЗДАНИЯ / РЕДАКТИРОВАНИЯ ПРОФИЛЯ ==================
func processProfileCreationEdit(
    ctx context.Context,
    api *maxbot.Api,
    chatID int64,
    state *UserState,
    text string,
    attachments []interface{},
    payload string,
) bool {
    //fmt.Println("[EDIT] зашел в processProfileCreationEdit")
	//fmt.Println("[INPUT DEBUG] text:", text, "payload:", payload)
	
	// Получаем или создаём пользователя
    user, ok := users[chatID]
    if !ok {
        user = &UserState{ChatID: chatID}
        users[chatID] = user
    }




    // ================== NAME ==================
    if state.Step == "waiting_name" ||
        state.Step == "edit_name_profile" {
		//fmt.Println("🔥 зашел waiting_name")
        state.Name = text
        	
        if strings.HasPrefix(state.Step, "edit_") {
            saveProfileField(chatID, "name", state.Name)

            keyboard := getEditKeyboard()
            showUserProfile(ctx, api, chatID, keyboard)

        } else {
            state.Step = "gender_select"
            genderKeyboard(api, chatID, "Приятно познакомиться, "+state.Name+"\nВыберите ваш пол:")
           
            return true
        }

        state.Step = ""
        return true
    }

    // ================== GENDER ==================
	if state.Step == "gender_select" || state.Step == "edit_gender_profile" {
		handled := processGenderSelection(ctx, api, chatID, payload)
		if !handled {
			return false
		}

		if strings.HasPrefix(state.Step, "edit_") {
			// Редактирование — обновляем поле, показываем профиль
			saveProfileField(chatID, "gender", state.Gender)
			keyboard := getEditKeyboard()
			showUserProfile(ctx, api, chatID, keyboard)
		} else {
			// Создание анкеты — переходим к следующему шагу
			state.Step = "city_profile"
			
			sendMessage(ctx, api, chatID, "🏙 Введите первые буквы города:")
		}
       	return true
	}

// ================== ВВОД ГОРОДА (ПОИСК) ==================

 


	if payload == "city_profile" {

		state.IsEditing = true
		state.EditField = "city"

		state.Step = "waiting_city"        // ✅ профиль (создание)
		state.CityContext = "cityprofile"  // ✅ контекст

		sendMessage(ctx, api, chatID, "Введите первые буквы города:")
		return true
	}





	if payload == "edit_city_profile" {

		state.IsEditing = true
		state.EditField = "city"

		state.Step = "edit_city_profile"
		state.CityContext = "cityeditprofile"

		sendMessage(ctx, api, chatID, "Введите первые буквы города:")

		return true
	}

	
	
	
	// ================== Телефон ==================
	if state.Step == "waiting_phone" || state.Step == "edit_phone_profile" {

		raw := strings.TrimSpace(text)

		// Оставляем только цифры
		digits := ""
		for _, r := range raw {
			if r >= '0' && r <= '9' {
				digits += string(r)
			}
		}

		// 8XXXXXXXXXX -> +7XXXXXXXXXX
		if len(digits) == 11 && digits[0] == '8' {
			digits = "7" + digits[1:]
		}

		// 7XXXXXXXXXX -> +7XXXXXXXXXX
		if len(digits) == 11 && digits[0] == '7' {
			digits = "+" + digits
		} else {
			sendMessage(ctx, api, chatID, "❌ Введите номер в формате +7XXXXXXXXXX")
			return true
		}

		if !strings.HasPrefix(digits, "+7") || len(digits) != 12 {
			sendMessage(ctx, api, chatID, "❌ Неверный номер. Пример: +7XXXXXXXXXX")
			return true
		}

		state.Phone = digits

		// ===== ЕСЛИ РЕДАКТИРОВАНИЕ =====
		if strings.HasPrefix(state.Step, "edit_") {
			saveProfileField(chatID, "phone", state.Phone)

			keyboard := getEditKeyboard()
			showUserProfile(ctx, api, chatID, keyboard)
			return true
		}


// ===== ПЕРЕХОД К ВВОДУ MAX =====
	state.Step = "waiting_max"

	// 1. загрузка
	photo, err := api.Uploads.UploadPhotoFromFile(ctx, "output.mp4")
	if err != nil {
		fmt.Println("upload error:", err)
		return true
	}

	// 2. сообщение
	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText("Отправьте вашу ссылку MAX:\n\n1. ⚙️ Настройки\n2. 🔗 Пригласить друзей").
		AddPhoto(photo)

	// 3. отправка
	err = api.Messages.Send(ctx, msg)
	if err != nil {
		fmt.Println("send error:", err)
	}

	return true
	
	
	
	
	}

	// ================== MAX ==================
	if state.Step == "waiting_max" {

		text = strings.TrimSpace(text)

		match := maxRegex.FindString(text)

		if match == "" {
			sendMessage(ctx, api, chatID,
				"❌ Нажмите поделиться и отправте ссылку")
			return true
		}

		state.Max = match

		// ===== создание =====
		state.Step = ""
		saveProfileToDB(state)

		state.Step = "main_menu"

		sendMessage(ctx, api, chatID,
			fmt.Sprintf("✅ Профиль создан!"),
		)

		commonStartHandler(ctx, api, chatID)

		return true
	}

    // ================== PHOTO ==================
	if state.Step == "edit_photo_profile" {

		if len(attachments) == 0 {
			return true // ❗ ничего не пишем
		}

		for _, a := range attachments {
			photo, ok := a.(*schemes.PhotoAttachment)
			if !ok {
				continue
			}

			token := photo.Payload.Token

			fmt.Println("📸 Фото получено:", token)

			saveProfileField(chatID, "photo_url", token)

			state.PhotoURL = token
		}

		state.Step = ""

		keyboard := getEditKeyboard()
		showUserProfile(ctx, api, chatID, keyboard)

		return true
	}
   




// ===== ФОТО =====

return false
}
/////конец



// ========================================================
// processStep — обработка шага объекта (город, текст)
// ========================================================

func processStep(ctx context.Context, api *maxbot.Api, chatID int64, text string, payload string) bool {

    //fmt.Println("🔥 CITY INPUT TRIGGERED: зашел в processStep")
	

    // ✅ Получаем state
    state, ok := users[chatID]
    if !ok || state == nil {
        //fmt.Println("[WARN] state не найден для chatID=", chatID)
        return false
    }

    //fmt.Println("🔥 CITY INPUT TRIGGERED: state.Step =", state.Step)
    //fmt.Println("🔥 CITY INPUT TRIGGERED: state.CityContext =", state.CityContext)

    // ======================================================
    // 🔥 ОБРАБОТКА ВЫБОРА ГОРОДА (КНОПКИ city_)
    // ======================================================
    if strings.HasPrefix(payload, "city_") {
        //fmt.Println("🔥 DEBUG STATE:", state.Step, state.CityContext)
        handled := processCitySelection(ctx, api, chatID, payload, state)
        if !handled {
            sendMessage(ctx, api, chatID, "Город не найден")
            return true
        }

        //fmt.Println("🔥 CITY SELECTED:", state.City, state.Region, "CTX:", state.CityContext)

		
		switch state.CityContext {

        // ===== СОЗДАНИЕ ОБЪЕКТА =====
		case "cityobj":
			state.Step = "obj_street"
			state.CityContext = "" // 🔥 ВАЖНО
			startStep(ctx, api, chatID, state)
			return true

        // ===== РЕДАКТИРОВАНИЕ ОБЪЕКТА =====
        case "cityeditobj":
            updateObjectField(state.CurrentObjectID, "city", state.City)
            updateObjectField(state.CurrentObjectID, "region", state.Region)

            state.Step = ""
            state.CityContext = ""

            obj := getObjectByID(state.CurrentObjectID)
            showEditKeyboard(ctx, api, chatID, obj)
            return true

        // ===== СОЗДАНИЕ АНКЕТЫ =====
        case "cityprofile":
            saveProfileField(chatID, "city", state.City)
            saveProfileField(chatID, "region", state.Region)
            saveProfileField(chatID, "tz", state.Tz)

            state.Step = "waiting_phone"
            state.CityContext = ""

            sendMessage(ctx, api, chatID,
                fmt.Sprintf("🏙 %s (%s)\n\nВведите телефон:", state.City, state.Region),
            )
            return true

        // ===== РЕДАКТИРОВАНИЕ АНКЕТЫ =====
        case "cityeditprofile":
            saveProfileField(chatID, "city", state.City)
            saveProfileField(chatID, "region", state.Region)
            saveProfileField(chatID, "tz", state.Tz)

            state.Step = ""
            state.CityContext = ""

            showUserProfile(ctx, api, chatID, getEditKeyboard())
            return true

        // ===== ФИЛЬТР =====
		case "filtercity":
			saveProfileField(chatID, "filter_city", state.City)
			
			saveProfileField(chatID, "filter_region", state.Region)

			state.Step = ""

			main_menu(ctx, api, chatID, state)
			return true  //эта строчка
			
        }

        return true
    }

    // ======================================================
    // 🔥 ОБРАБОТКА ТЕКСТА (ввод города)
    // ======================================================
    if payload == "" {

        // 🔥 ЕСЛИ СЕЙЧАС ВЫБОР ГОРОДА
        if state.Step == "obj_city" ||
            state.Step == "edit_city_obj" ||
            state.Step == "waiting_city" ||
            state.Step == "edit_city_profile" ||
			
			
			state.Step == "filter_city" ||
            state.CityContext == "cityobj" ||
            state.CityContext == "cityeditobj" ||
            state.CityContext == "cityprofile" ||
			state.CityContext == "filtercity" ||
            state.CityContext == "cityeditprofile" {

            trimmed := strings.TrimSpace(text)

            if trimmed == "" {
                sendMessage(ctx, api, chatID, "Введите первые буквы города")
                return true
            }

            //fmt.Println("🔥 SEARCH CITY:", trimmed)

            sendCitySelection(api, chatID, trimmed, 5)
            return true
        }

        // 👉 ВСЁ ОСТАЛЬНОЕ
        handleTextStep(ctx, api, chatID, text, state)
        return true
    }

    return false
}











func handleUpdate(ctx context.Context, api *maxbot.Api, upd interface{}) {
    switch u := upd.(type) {
    case *schemes.MessageCallbackUpdate:
        handleCallback(ctx, api, u) // передаём весь объект
    case *schemes.MessageCreatedUpdate:
        handleMessage(ctx, api, u) // передаём весь объект
    default:
        //fmt.Println("Неизвестный тип обновления")
    }
}













// ========================================================
// 🟢 nextStep — возвращает следующий шаг для объекта
// ========================================================
func nextStep(state *UserState) string {

	if state.ObjCategory == "" {
		return ""
	}

	steps, ok := objectFlows[state.ObjCategory]
	if !ok || len(steps) == 0 {
		return ""
	}

	for i, step := range steps {
		if step == state.Step {
			if i+1 < len(steps) {
				return steps[i+1]
			}
			return ""
		}
	}

	return ""
}

// ========================================================
// 🟢 startStep — отправляет вопрос пользователю по текущему шагу
// ========================================================
func startStep(ctx context.Context, api *maxbot.Api, chatID int64, state *UserState) {

    //fmt.Println("➡ STEP:", state.Step)

    switch state.Step {

    case "obj_city":
        sendMessage(ctx, api, chatID, "Введите первые буквы города")

    case "obj_street":
        sendMessage(ctx, api, chatID, "Введите улицу")
		
	case "obj_land_area":
		sendMessage(ctx, api, chatID, "Введите площадь участка в сотках:")

    case "obj_house":
        sendMessage(ctx, api, chatID, "Введите номер дома")

    case "obj_apartment":
        sendMessage(ctx, api, chatID, "Введите квартиру")

    case "obj_rooms":
        sendMessage(ctx, api, chatID, "Введите количество комнат")

    case "obj_area_total":
        sendMessage(ctx, api, chatID, "Введите общую площадь")

    case "obj_area_kitchen":
        sendMessage(ctx, api, chatID, "Введите площадь кухни")

    case "obj_area_living":
        sendMessage(ctx, api, chatID, "Введите жилую площадь")

    case "obj_floor":
        sendMessage(ctx, api, chatID, "Введите этаж")

    case "obj_floors_total":
        sendMessage(ctx, api, chatID, "Введите этажей в доме")

    case "obj_rooms_type":
        sendMessageWithKeyboard(ctx, api, chatID, "Тип комнат:", getRoomTypeKeyboard())

    case "obj_bathroom":
        sendMessageWithKeyboard(ctx, api, chatID, "Санузел:", getBathroomKeyboard())

    case "obj_balcony":
        sendMessageWithKeyboard(ctx, api, chatID, "Балкон:", getBalconyKeyboard())

    case "obj_windows":
        sendMessageWithKeyboard(ctx, api, chatID, "Окна:", getWindowsKeyboard())

    case "obj_repair":
        sendMessageWithKeyboard(ctx, api, chatID, "Ремонт:", getRepairKeyboard())

    case "obj_sale_type":
        sendMessageWithKeyboard(ctx, api, chatID, "Тип продажи:", getSaleTypeKeyboard())

    case "obj_house_type":
        sendMessageWithKeyboard(ctx, api, chatID, "Тип дома:", getHouseTypeKeyboard())
		
	case "obj_garage_type":
        sendMessageWithKeyboard(ctx, api, chatID, "Тип гаража:", getGarageTypeKeyboard())

    case "obj_year_built":
        sendMessage(ctx, api, chatID, "Введите год постройки")

    case "obj_security":
        sendMessageWithKeyboard(ctx, api, chatID, "Есть охрана?", getSecurityKeyboard())

    case "obj_description":
        sendMessage(ctx, api, chatID, "Введите описание")

    case "obj_price":
        sendMessage(ctx, api, chatID, "Введите цену")

    case "obj_photo":
        sendMessage(ctx, api, chatID, "📸 Отправь фото и нажми 'Готово'")
			
			
    }
}

// ========================================================
// 🟢 handleTextStep — обработка текста пользователя
// ========================================================
func handleTextStep(ctx context.Context, api *maxbot.Api, chatID int64, text string, state *UserState) {
    if state == nil || text == "" {
        return
    }

	// 🔹 Если режим редактирования — НО НЕ ГОРОД
	if state.IsEditing && state.EditField != "city" {
		handleEditTextStep(ctx, api, chatID, text, state)
		return
	}


    //fmt.Println("[TEXT]", chatID, "STEP:", state.Step, "TEXT:", text)

    // вспомогательная функция для перехода к следующему шагу
    nextStepOrFinish := func() {
        next := nextStep(state)
        if next == "" {
            finishObject(ctx, api, chatID, state)
            return
        }
        state.Step = next
        startStep(ctx, api, chatID, state)
    }
	

    switch state.Step {


		
	 




    case "obj_city":
		    // 🔥 Определяем контекст
        if state.IsEditing {
            state.CityContext = "cityeditobj"
        } else {
            state.CityContext = "cityobj"
        }
		handled := processCitySelection(ctx, api, chatID, text, state)
        if !handled {
            //sendMessage(ctx, api, chatID, "Город не найден, попробуйте ещё раз")
            return
        }
        nextStepOrFinish()
		

    case "obj_street":
        state.ObjStreet = text
        nextStepOrFinish()

    case "obj_house":
        state.ObjHouse = text
        nextStepOrFinish()

    case "obj_apartment":
        state.ObjApartment = text
        nextStepOrFinish()

    case "obj_rooms":
        v, err := strconv.Atoi(text)
        if err != nil {
            sendMessage(ctx, api, chatID, "Введите число")
            return
        }
        state.ObjRooms = v
        nextStepOrFinish()

    case "obj_area_total":
        v, err := strconv.ParseFloat(text, 64)
        if err != nil {
            sendMessage(ctx, api, chatID, "Введите число")
            return
        }
        state.ObjAreaTotal = v
        nextStepOrFinish()

    case "obj_area_kitchen":
        v, err := strconv.ParseFloat(text, 64)
        if err != nil {
            sendMessage(ctx, api, chatID, "Введите число")
            return
        }
        state.ObjAreaKitchen = v
        nextStepOrFinish()

    case "obj_area_living":
        v, err := strconv.ParseFloat(text, 64)
        if err != nil {
            sendMessage(ctx, api, chatID, "Введите число")
            return
        }
        state.ObjAreaLiving = v
        nextStepOrFinish()
		
	case "obj_land_area":
		v, err := strconv.ParseFloat(text, 64)
		if err != nil {
			sendMessage(ctx, api, chatID, "Введите число")
			return
		}
		state.ObjLandArea = v // ⚡ вот здесь сохраняем значение
		//fmt.Println("[DEBUG] obj_land_area saved:", state.ObjLandArea)
		nextStepOrFinish()

    case "obj_floor":
        v, err := strconv.Atoi(text)
        if err != nil {
            sendMessage(ctx, api, chatID, "Введите число")
            return
        }
        state.ObjFloor = v
        nextStepOrFinish()

    case "obj_floors_total":
        v, err := strconv.Atoi(text)
        if err != nil {
            sendMessage(ctx, api, chatID, "Введите число")
            return
        }
        state.ObjFloorsTotal = v
        nextStepOrFinish()

    case "obj_year_built":
        v, err := strconv.Atoi(text)
        if err != nil {
            sendMessage(ctx, api, chatID, "Введите год")
            return
        }
        state.ObjYearBuilt = v
        nextStepOrFinish()

    case "obj_description":
        state.ObjDescription = &text
        nextStepOrFinish()

    case "obj_price":
        v, err := strconv.Atoi(strings.ReplaceAll(text, " ", ""))
        if err != nil {
            sendMessage(ctx, api, chatID, "Введите число")
            return
        }
        state.ObjPrice = v
        nextStepOrFinish()
		


	case "balance_input":

		amount, err := strconv.Atoi(text)
		if err != nil || amount < 100 {
			sendMessage(ctx, api, chatID, "❌ Минимальная сумма пополнения — 100 ₽")
			return
		}

		// создание платежа
		pay, err := createYooKassaPayment(
			amount,
			fmt.Sprintf("Пополнение %d", chatID),
			chatID,
			0,
		)
		if err != nil {
			sendMessage(ctx, api, chatID, "❌ Ошибка создания платежа")
			return
		}

		// сохранение в БД
		if _, err := db.Exec(`
			INSERT INTO payments (chat_id, payment_id, amount, status, days)
			VALUES (?, ?, ?, 'pending', ?)
		`, chatID, pay.ID, amount, 0); err != nil {
			sendMessage(ctx, api, chatID, "❌ Ошибка сохранения платежа")
			return
		}

		// сообщение пользователю
		msg := maxbot.NewMessage().
			SetChat(chatID).
			SetText(fmt.Sprintf(
				"💳 Счёт создан\n💰 %d ₽\n👇 Нажмите кнопку ниже для оплаты",
				amount,
			)).
			AddKeyboard(getPayKeyboard(pay.Confirmation.URL))

		api.Messages.Send(ctx, msg)				
					
		}
}

func getPayKeyboard(url string) *maxbot.Keyboard {
	
	kb := &maxbot.Keyboard{}

	kb.AddRow().
	    AddLink("💳 Оплатить", schemes.POSITIVE, url)

	kb.AddRow().
		AddCallback("️Выход", schemes.DEFAULT, "main_menu")

	return kb
}

// ========================================================
// 🟢 handleCallbackStep — колбеки для кнопок
// ========================================================
func handleCallbackStep(ctx context.Context, api *maxbot.Api, chatID int64, payload string, state *UserState) bool {
//fmt.Println("[FLOW] HANDLE STEP:", payload, "STEP:", state.Step)
    // ================= ОТКРЫТИЕ ОБЪЕКТА =================
	if strings.HasPrefix(payload, "open_object_") {

		idStr := strings.TrimPrefix(payload, "open_object_")

		objID, err := strconv.Atoi(idStr)
		if err != nil {
			sendMessage(ctx, api, chatID, "Ошибка ID")
			return true
		}

		obj, err := loadObjectByID(objID)
		if err != nil {
			sendMessage(ctx, api, chatID, "Объект не найден")
			return true
		}

		// ✅ СОХРАНЯЕМ ОДИН ID
		state.CurrentObjectID = objID

		//fmt.Println("[DEBUG] OPEN OBJECT -> CurrentObjectID =", state.CurrentObjectID)

		if obj.OwnerID == chatID {
			showObject(ctx, api, chatID, obj, getObjectMainKeyboard())
		} else {
			showObject(ctx, api, chatID, obj, getPublicObjectKeyboard(obj.OwnerID))
		}

		return true
	}
    // ================= ПАРАМЕТРЫ ОБЪЕКТА =================
	// helper
	nextStepOrFinish := func() {
		next := nextStep(state)
		if next == "" {
			finishObject(ctx, api, chatID, state)
			return
		}
		state.Step = next
		startStep(ctx, api, chatID, state)
	}

	// ================== ОБРАБОТКА СОЗДАНИЯ НОВОГО ОБЪЕКТА ==================
if strings.HasPrefix(payload, "create_object_") {

	action := strings.TrimPrefix(payload, "create_object_")

	state.ObjAction = action

	// ❗ ВАЖНО: категорию берём из state (она уже должна быть выбрана)
	category := state.ObjCategory

	if category == "" {
		sendMessage(ctx, api, chatID, "❌ Сначала выберите категорию")
		return true
	}

	// проверка уже существующих
	var count int
	var balance int

	_ = db.QueryRow(`
		SELECT COUNT(*) 
		FROM objects 
		WHERE owner_id=? AND category=? AND action=?`,
		chatID, category, action,
	).Scan(&count)

	_ = db.QueryRow(`
		SELECT balance 
		FROM users 
		WHERE user_id=?`,
		chatID,
	).Scan(&balance)

	// 🎁 логика
	useFree := false

	if count == 0 {
		useFree = true
	} else {
		if balance < 100 {
			sendMessageWithKeyboard(ctx, api, chatID,
				"❌ Уже есть объявление в категории\n💰 Нужно 100 ₽",
				getBalanceKeyboard(),
			)
			return true
		}
	}

	state.UseFree = useFree

	state.Step = "obj_city"
	state.CityContext = "cityobj"

	startStep(ctx, api, chatID, state)

	return true
}





	// ================= ПАРАМЕТРЫ ОБЪЕКТА =================getBalanceKeyboard

	if strings.HasPrefix(payload, "room_type_") {
		state.ObjRoomType = strings.TrimPrefix(payload, "room_type_")
		nextStepOrFinish()
		return true
	}

	if strings.HasPrefix(payload, "bathroom_") {
		state.ObjBathroom = strings.TrimPrefix(payload, "bathroom_")
		nextStepOrFinish()
		return true
	}

	if strings.HasPrefix(payload, "balcony_") {
		state.ObjBalcony = strings.TrimPrefix(payload, "balcony_")
		nextStepOrFinish()
		return true
	}

	if strings.HasPrefix(payload, "windows_") {
		state.ObjWindows = strings.TrimPrefix(payload, "windows_")
		nextStepOrFinish()
		return true
	}

	if strings.HasPrefix(payload, "repair_") {
		state.ObjRepair = strings.TrimPrefix(payload, "repair_")
		nextStepOrFinish()
		return true
	}

	if strings.HasPrefix(payload, "sale_type_") {
		state.ObjSaleType = strings.TrimPrefix(payload, "sale_type_")
		nextStepOrFinish()
		return true
	}

	if strings.HasPrefix(payload, "house_type_") {
		state.ObjHouseType = strings.TrimPrefix(payload, "house_type_")
		nextStepOrFinish()
		return true
	}

	if strings.HasPrefix(payload, "garage_type_") {
		state.ObjGarageType = strings.TrimPrefix(payload, "garage_type_")
		nextStepOrFinish()
		return true
	}

	if strings.HasPrefix(payload, "security_") {
		state.ObjSecurity = strings.TrimPrefix(payload, "security_")
		nextStepOrFinish()
		return true
	}
	
	
    // ================= УДАЛЕНИЕ =================
    if payload == "obj_delete" {
        sendMessageWithKeyboard(ctx, api, chatID,
            "❗ Вы уверены, что хотите удалить объект?",
            getDeleteConfirmKeyboard(),
        )
        return true
    }

    if payload == "obj_delete_confirm" {
        deleteObjectFromDB(chatID, state.CurrentObjectID)
        state.CurrentObjectID = 0
        showUserObjectsList(ctx, api, chatID, state)
        return true
    }

    if payload == "obj_delete_cancel" {
        obj, err := loadObjectByID(state.CurrentObjectID)
        if err != nil {
            sendMessage(ctx, api, chatID, "Ошибка загрузки объекта")
            return true
        }

        showObject(ctx, api, chatID, obj, getObjectMainKeyboard())
        return true
    }

    if payload == "obj_back" {
        commonStartHandler(ctx, api, chatID)
        return true
    }
    
	// ================= УДАЛЕНИЕ ФОТО =================
	if strings.HasPrefix(payload, "delete_photo_") {

		indexStr := strings.TrimPrefix(payload, "delete_photo_")
		index, _ := strconv.Atoi(indexStr)

		obj, err := loadObjectByID(state.CurrentObjectID)
		if err != nil {
			sendMessage(ctx, api, chatID, "Ошибка загрузки объекта")
			return true
		}

		if index < 0 || index >= len(obj.Photos) {
			sendMessage(ctx, api, chatID, "Ошибка индекса фото")
			return true
		}

		token := obj.Photos[index]

		_, err = db.Exec(`
			DELETE FROM object_photos 
			WHERE object_id = ? AND photo_token = ?
		`, obj.ID, token)

		if err != nil {
			sendMessage(ctx, api, chatID, "❌ Ошибка удаления")
			return true
		}

		sendMessage(ctx, api, chatID, "🗑 Фото удалено")

		// 🔥 обновляем список фото
		handleEditCallback(ctx, api, chatID, "edit_photos_obj")

		return true
	}
	
	// ================= ДОБАВИТЬ ФОТО =================

	if payload == "add_photo_obj" {

		//fmt.Println("📸 EDIT → ADD PHOTO")

		// 🔥 используем тот же шаг
		state.Step = "obj_photo"

		// очистить временные фото (как при создании)
		state.ObjPhotos = nil

		sendMessageWithKeyboard(ctx, api, chatID,
			"📸 Отправь фото и нажми 'Готово'",
			getPhotoKeyboard(),
		)

		return true
	}	


    // ================= КОНТАКТ =================
	if strings.HasPrefix(payload, "contact_owner_") {
		idStr := strings.TrimPrefix(payload, "contact_owner_")

		ownerID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			sendMessage(ctx, api, chatID, "❌ Ошибка ID")
			return true
		}

		profile, err := loadProfileFromDB(ownerID)
		if err != nil || profile == nil {
			sendMessage(ctx, api, chatID, "❌ Профиль не найден")
			return true
		}

		showUserProfile(
			ctx,
			api,
			chatID,
			sendProfileMenuGosti(profile),
		)

		return true
	}

    // ================= ФОТО =================
    if payload == "photo_delete_last" {
        if len(state.ObjPhotos) > 0 {
            state.ObjPhotos = state.ObjPhotos[:len(state.ObjPhotos)-1]
            sendMessage(ctx, api, chatID, fmt.Sprintf("🗑 Последнее фото удалено. Всего: %d", len(state.ObjPhotos)))
        }
        return true
    }

    if payload == "photo_clear" {
        state.ObjPhotos = []string{}
        sendMessage(ctx, api, chatID, "🗑 Все фото удалены")
        return true
    }

	if payload == "photo_done" {

		// ================= РЕДАКТИРОВАНИЕ =================
		if state.CurrentObjectID != 0 {

			for _, token := range state.ObjPhotos {
				_, _ = db.Exec(`
					INSERT INTO object_photos (object_id, photo_token)
					VALUES (?, ?)
				`, state.CurrentObjectID, token)
			}

			state.ObjPhotos = nil

			sendMessage(ctx, api, chatID, "📸 Фото добавлены")

			handleEditCallback(ctx, api, chatID, "edit_photos_obj")
			return true
		}

		// ================= СОЗДАНИЕ =================
		// 🎁 бесплатный слот
		finishObject(ctx, api, chatID, state)
		return true
	}

	 // ================= МЕНЮ =================
	if payload == "buy_menu" {
		sendMessageWithKeyboard(
			ctx, api, chatID,
			"🏠 Купить — выберите категорию",
			getCategoryKeyboard(chatID, "buy"),
		)
		return true
	}

	if payload == "sell_menu" {
		sendMessageWithKeyboard(
			ctx, api, chatID,
			"💸 Продать — выберите категорию",
			getCategoryKeyboard(chatID, "sell"),
		)
		return true
	}

	if payload == "rent_in_menu" {
		sendMessageWithKeyboard(
			ctx, api, chatID,
			"📦 Снять — выберите категорию",
			getCategoryKeyboard(chatID, "rent_in"),
		)
		return true
	}

	if payload == "rent_out_menu" {
		sendMessageWithKeyboard(
			ctx, api, chatID,
			"📤 Сдать — выберите категорию",
			getCategoryKeyboard(chatID, "rent_out"),
		)
		return true
	}
	
	// ============кнопка к списку
	if payload == "back_to_list" {
		state := users[chatID]
		showUserObjectsList(ctx, api, chatID, state)
		return true
	}






    return false
}

func parseAction(payload string) (action, category string) {

	if strings.HasPrefix(payload, "sell_") {
		return "sell", strings.TrimPrefix(payload, "sell_")
	}

	if strings.HasPrefix(payload, "buy_") {
		return "buy", strings.TrimPrefix(payload, "buy_")
	}

	if strings.HasPrefix(payload, "rent_in_") {
		return "rent_in", strings.TrimPrefix(payload, "rent_in_")
	}

	if strings.HasPrefix(payload, "rent_out_") {
		return "rent_out", strings.TrimPrefix(payload, "rent_out_")
	}

	return "", ""
}

//очистка перед созданием объекта
func resetObjectState(state *UserState) {
	state.ObjCategory = ""
	state.ObjPhotos = nil
	state.CurrentObjectID = 0

	state.ObjRooms = 0
	state.ObjAreaTotal = 0
	state.ObjLandArea = 0
	state.ObjPrice = 0

	state.ObjStreet = ""
	state.ObjHouse = ""
	state.ObjApartment = ""

empty := ""
state.ObjDescription = &empty
}

// ========================================================
// 🔥 startEditStep — отправляет вопрос пользователю по текущему шагу редактирование
// ========================================================
func startEditStep(ctx context.Context, api *maxbot.Api, chatID int64, state *UserState) {
//func startEdit(ctx context.Context, api *maxbot.Api, chatID int64, state *UserState) {

    //fmt.Println("➡ STEP:", state.Step)

    switch state.Step {

    case "obj_city":
	    //fmt.Println("➡ зашел edit_city_obj")
		state.CityContext = "cityeditobj"
		sendMessage(ctx, api, chatID, "Введите первые буквы города")

    case "obj_street":
        sendMessage(ctx, api, chatID, "Введите улицу")
		
	case "obj_land_area":
		sendMessage(ctx, api, chatID, "Введите площадь участка в сотках:")

    case "obj_house":
        sendMessage(ctx, api, chatID, "Введите номер дома")

    case "obj_apartment":
        sendMessage(ctx, api, chatID, "Введите квартиру")

    case "obj_rooms":
        sendMessage(ctx, api, chatID, "Введите количество комнат")

    case "obj_area_total":
        sendMessage(ctx, api, chatID, "Введите общую площадь")

    case "obj_area_kitchen":
        sendMessage(ctx, api, chatID, "Введите площадь кухни")

    case "obj_area_living":
        sendMessage(ctx, api, chatID, "Введите жилую площадь")

    case "obj_floor":
        sendMessage(ctx, api, chatID, "Введите этаж")

    case "obj_floors_total":
        sendMessage(ctx, api, chatID, "Введите этажей в доме")

    case "obj_rooms_type":
        sendMessageWithKeyboard(ctx, api, chatID, "Тип комнат:", getRoomTypeKeyboard())

    case "obj_bathroom":
        sendMessageWithKeyboard(ctx, api, chatID, "Санузел:", getBathroomKeyboard())

    case "obj_balcony":
        sendMessageWithKeyboard(ctx, api, chatID, "Балкон:", getBalconyKeyboard())

    case "obj_windows":
        sendMessageWithKeyboard(ctx, api, chatID, "Окна:", getWindowsKeyboard())

    case "obj_repair":
        sendMessageWithKeyboard(ctx, api, chatID, "Ремонт:", getRepairKeyboard())

    case "obj_sale_type":
        sendMessageWithKeyboard(ctx, api, chatID, "Тип продажи:", getSaleTypeKeyboard())

    case "obj_house_type":
        sendMessageWithKeyboard(ctx, api, chatID, "Тип дома:", getHouseTypeKeyboard())
		
	case "obj_garage_type":
        sendMessageWithKeyboard(ctx, api, chatID, "Тип гаража:", getGarageTypeKeyboard())

    case "obj_year_built":
        sendMessage(ctx, api, chatID, "Введите год постройки")

    case "obj_security":
        sendMessageWithKeyboard(ctx, api, chatID, "Есть охрана?", getSecurityKeyboard())

    case "obj_description":
        sendMessage(ctx, api, chatID, "Введите описание")

    case "obj_price":
        sendMessage(ctx, api, chatID, "Введите цену")

    case "obj_photo":
        sendMessage(ctx, api, chatID, "📸 Отправь фото и нажми 'Готово'")
			
			
    }
}



// ========================================================
// 🔥 handleEditTextStep — обработка текста пользователя редактирование
// ========================================================
func handleEditTextStep(ctx context.Context, api *maxbot.Api, chatID int64, text string, state *UserState) {
    if state == nil || text == "" {
        return
    }

    //fmt.Println("[EDIT TEXT]", chatID, "STEP:", state.Step, "TEXT:", text)

    // =====================
    // 🔥 РЕЖИМ РЕДАКТИРОВАНИЯ
    // =====================
    if state.IsEditing {

        //fmt.Println("[EDIT MODE] field:", state.EditField, "value:", text)

        switch state.EditField {
		
		        

        case "city":
		    state.CityContext = "cityeditobj"
            updateObjectField(state.CurrentObjectID, "city", text)

        case "street":
            updateObjectField(state.CurrentObjectID, "street", text)

        case "house":
            updateObjectField(state.CurrentObjectID, "house", text)

        case "apartment":
            updateObjectField(state.CurrentObjectID, "apartment", text)

        case "rooms":
            v, _ := strconv.Atoi(text)
            updateObjectField(state.CurrentObjectID, "rooms", v)

        case "area_total":
            v, _ := strconv.ParseFloat(text, 64)
            updateObjectField(state.CurrentObjectID, "area_total", v)

        case "area_kitchen":
            v, _ := strconv.ParseFloat(text, 64)
            updateObjectField(state.CurrentObjectID, "area_kitchen", v)

        case "area_living":
            v, _ := strconv.ParseFloat(text, 64)
            updateObjectField(state.CurrentObjectID, "area_living", v)

        case "floor":
            v, _ := strconv.Atoi(text)
            updateObjectField(state.CurrentObjectID, "floor", v)

        case "floors_total":
            v, _ := strconv.Atoi(text)
            updateObjectField(state.CurrentObjectID, "floors_total", v)

        case "year_built":
            v, _ := strconv.Atoi(text)
            updateObjectField(state.CurrentObjectID, "year_built", v)

        case "land_area":
            v, _ := strconv.ParseFloat(text, 64)
            updateObjectField(state.CurrentObjectID, "land_area", v)

        case "price":
            v, _ := strconv.Atoi(strings.ReplaceAll(text, " ", ""))
            updateObjectField(state.CurrentObjectID, "price", v)

        case "description":
            updateObjectField(state.CurrentObjectID, "description", text)
        
		}

        // ✅ СБРОС
        state.IsEditing = false
        state.EditField = ""
        state.Step = ""

        sendMessage(ctx, api, chatID, "✅ Сохранено")

        obj := getObjectByID(state.CurrentObjectID)
        showEditKeyboard(ctx, api, chatID, obj)

        return
    }
}









// ========================================================
// 🔥 handleEditCallback — обработка кнопок редактирования
// ========================================================
func handleEditCallback(ctx context.Context, api *maxbot.Api, chatID int64, payload string) {

    fmt.Printf("\n[DEBUG] CALLBACK НАЖАТ: chatID=%d, payload='%s'\n", chatID, payload)


    
	// получаем state
    state, ok := users[chatID]
    if !ok {
        //fmt.Println("[ERROR] state не найден:", chatID)
        return
    }

	if state.CurrentObjectID == 0 {
		//fmt.Println("[DEBUG] EDIT SKIPPED (no object, creation mode)")
		return
	}


    fmt.Printf("[DEBUG] ДО: step='%s', objectID=%d\n", state.Step, state.CurrentObjectID)

    // загружаем объект
    obj := getObjectByID(state.CurrentObjectID)
    if obj == nil {
        //fmt.Println("[ERROR] объект не найден:", state.CurrentObjectID)
        return
    }

    // =========================
    // 🔘 ВЫБОР ИЗ КЛАВИАТУРЫ (сразу сохраняем)
    // =========================

    handleSelect := func(field, value string) {
        fmt.Printf("[EDIT SELECT] %s = %s\n", field, value)

        updateObjectField(state.CurrentObjectID, field, value)

        sendMessage(ctx, api, chatID, "✅ Сохранено")

        obj := getObjectByID(state.CurrentObjectID)
        showEditKeyboard(ctx, api, chatID, obj)
    }

    if strings.HasPrefix(payload, "room_type_") {
        handleSelect("room_type", strings.TrimPrefix(payload, "room_type_"))
        return
    }

    if strings.HasPrefix(payload, "bathroom_") {
        handleSelect("bathroom", strings.TrimPrefix(payload, "bathroom_"))
        return
    }

    if strings.HasPrefix(payload, "balcony_") {
        handleSelect("balcony", strings.TrimPrefix(payload, "balcony_"))
        return
    }

    if strings.HasPrefix(payload, "windows_") {
        handleSelect("windows", strings.TrimPrefix(payload, "windows_"))
        return
    }

    if strings.HasPrefix(payload, "repair_") {
        handleSelect("repair", strings.TrimPrefix(payload, "repair_"))
        return
    }

    if strings.HasPrefix(payload, "sale_type_") {
        handleSelect("sale_type", strings.TrimPrefix(payload, "sale_type_"))
        return
    }

    if strings.HasPrefix(payload, "house_type_") {
        handleSelect("house_type", strings.TrimPrefix(payload, "house_type_"))
        return
    }

    if strings.HasPrefix(payload, "garage_type_") {
        handleSelect("garage_type", strings.TrimPrefix(payload, "garage_type_"))
        return
    }

    if strings.HasPrefix(payload, "security_") {
        handleSelect("security", strings.TrimPrefix(payload, "security_"))
        return
    }

    // =========================
    // ✏️ РЕДАКТИРОВАНИЕ ТЕКСТОМ
    // =========================

    startEdit := func(step, field string) {
        fmt.Printf("[EDIT INPUT] field=%s step=%s\n", field, step)

        state.IsEditing = true
        state.EditField = field
        state.Step = step

        startEditStep(ctx, api, chatID, state)
    }

    switch payload {



	case "edit_city_obj":
		//state.CityContext = "cityeditobj"
		startEdit("obj_city", "city") // 🔥 ВАЖНО
		//state.CityContext = "cityeditobj"
		return
		
		
		
		

    case "edit_street_obj":
        startEdit("obj_street", "street")
        return

    case "edit_house_obj":
        startEdit("obj_house", "house")
        return

    case "edit_apartment_obj":
        startEdit("obj_apartment", "apartment")
        return

    case "edit_rooms_obj":
        startEdit("obj_rooms", "rooms")
        return

    case "edit_area_total_obj":
        startEdit("obj_area_total", "area_total")
        return

    case "edit_area_kitchen_obj":
        startEdit("obj_area_kitchen", "area_kitchen")
        return

    case "edit_area_living_obj":
        startEdit("obj_area_living", "area_living")
        return

    case "edit_floor_obj":
        startEdit("obj_floor", "floor")
        return

    case "edit_floors_total_obj":
        startEdit("obj_floors_total", "floors_total")
        return

    case "edit_year_obj":
        startEdit("obj_year_built", "year_built")
        return

    case "edit_land_area_obj":
        startEdit("obj_land_area", "land_area")
        return

    case "edit_description_obj":
        startEdit("obj_description", "description")
        return

    case "edit_price_obj":
        startEdit("obj_price", "price")
        return

    // =========================
    // 🔘 КНОПКИ С ВЫБОРОМ (без EditField)
    // =========================

    case "edit_room_type_obj":
        state.Step = "obj_rooms_type"
        startEditStep(ctx, api, chatID, state)
        return

    case "edit_bathroom_obj":
        state.Step = "obj_bathroom"
        startEditStep(ctx, api, chatID, state)
        return

    case "edit_balcony_obj":
        state.Step = "obj_balcony"
        startEditStep(ctx, api, chatID, state)
        return

    case "edit_windows_obj":
        state.Step = "obj_windows"
        startEditStep(ctx, api, chatID, state)
        return

    case "edit_repair_obj":
        state.Step = "obj_repair"
        startEditStep(ctx, api, chatID, state)
        return

    case "edit_sale_type_obj":
        state.Step = "obj_sale_type"
        startEditStep(ctx, api, chatID, state)
        return

    case "edit_house_type_obj":
        state.Step = "obj_house_type"
        startEditStep(ctx, api, chatID, state)
        return

    case "edit_garage_type_obj":
        state.Step = "obj_garage_type"
        startEditStep(ctx, api, chatID, state)
        return

    case "edit_security_obj":
        state.Step = "obj_security"
        startEditStep(ctx, api, chatID, state)
        return
		
	//открываем фото
	case "edit_photos_obj":

		obj := getObjectByID(state.CurrentObjectID)
		if obj == nil {
			sendMessage(ctx, api, chatID, "Ошибка загрузки фото")
			return
		}

		kb := &maxbot.Keyboard{}

		// 📸 показываем фото по одному
		for i, token := range obj.Photos {

			msg := maxbot.NewMessage().
				SetChat(chatID).
				SetText(fmt.Sprintf("Фото %d/%d", i+1, len(obj.Photos)))

			photos := map[string]schemes.PhotoToken{
				"0": {Token: token},
			}

			msg.AddPhoto(&schemes.PhotoTokens{Photos: photos})

			// кнопка удалить конкретное фото
			delPayload := fmt.Sprintf("delete_photo_%d", i)
			k := &maxbot.Keyboard{}
			k.AddRow().AddCallback("❌ Удалить", schemes.NEGATIVE, delPayload)

			msg.AddKeyboard(k)

			api.Messages.Send(ctx, msg)
		}

		// нижняя клавиатура
		kb.AddRow().
			AddCallback("➕ Добавить фото", schemes.POSITIVE, "add_photo_obj")

		kb.AddRow().
			AddCallback("⬅️ Назад", schemes.DEFAULT, "edit_done_obj")

		sendMessageWithKeyboard(ctx, api, chatID,
			fmt.Sprintf("📸 Фото: %d", len(obj.Photos)),
			kb,
		)

		return
	

		
		

    // =========================
    // ✅ ГОТОВО
    // =========================

	case "edit_done_obj":

		obj, err := loadObjectByID(state.CurrentObjectID)
		if err != nil || obj == nil {
			sendMessage(ctx, api, chatID, "❌ Ошибка загрузки объекта")
			return
		}

		showObject(ctx, api, chatID, obj, getObjectMainKeyboard())

		state.IsEditing = false
		state.EditField = ""
		state.Step = ""

		return

	default:
		return
    }
}









// getObjectByID загружает объект из базы по ID
// getObjectByID — загрузка объекта по ID
func getObjectByID(objID int) *Object {
    db, err := sql.Open("sqlite3", DB_FILE)
    if err != nil {
        //fmt.Println("[ERROR] DB open:", err)
        return nil
    }
    defer db.Close()

    obj := &Object{}

    query := `
        SELECT 
            id, category,
            city, street, house, apartment,
            rooms, area_total, area_kitchen, area_living,
            floor, floors_total,
            room_type,
            bathroom, balcony, windows,
            repair, sale_type, house_type,
            year_built,
            security,
            land_area,
            garage_type,
            description,
            price
        FROM objects
        WHERE id = ?
    `

    err = db.QueryRow(query, objID).Scan(
        &obj.ID,
        &obj.Category,
        &obj.City,
        &obj.Street,
        &obj.House,
        &obj.Apartment,
        &obj.Rooms,
        &obj.AreaTotal,
        &obj.AreaKitchen,
        &obj.AreaLiving,
        &obj.Floor,
        &obj.FloorsTotal,
        &obj.RoomType,
        &obj.Bathroom,
        &obj.Balcony,
        &obj.Windows,
        &obj.Repair,
        &obj.SaleType,
        &obj.HouseType,
        &obj.YearBuilt,
        &obj.Security,
        &obj.LandArea,
        &obj.GarageType,
        &obj.Description,
        &obj.Price,
    )

    if err != nil {
        if err == sql.ErrNoRows {
            //fmt.Println("[INFO] Объект не найден:", objID)
        } else {
            //fmt.Println("[ERROR] getObjectByID:", err)
        }
        return nil
    }

	// ================= 📸 ЗАГРУЗКА ФОТО =================
	rows, err := db.Query(`
		SELECT photo_token 
		FROM object_photos 
		WHERE object_id = ?
	`, obj.ID)

	if err != nil {
		return obj
	}

	defer rows.Close()

	obj.Photos = make([]string, 0)

	for rows.Next() {
		var token string
		if err := rows.Scan(&token); err != nil {
			continue
		}
		obj.Photos = append(obj.Photos, token)
	}

	return obj
}



//Сохранение
func finishObject(ctx context.Context, api *maxbot.Api, chatID int64, state *UserState) {

	//fmt.Println("💾 СОХРАНЯЕМ:", state)

	id := saveObjectToDB(chatID, state)
	if id == 0 {
		sendMessage(ctx, api, chatID, "❌ Ошибка сохранения")
		return
	}

	// ================= СПИСАНИЕ УЖЕ РЕШЕНО РАНЬШЕ =================
	if state.UseFree {
		_, _ = db.Exec(`
			UPDATE users 
			SET free_ads = free_ads - 1 
			WHERE user_id=?`, chatID)

		//fmt.Println("🎁 использовано бесплатное объявление")
	} else {
		_, _ = db.Exec(`
			UPDATE users 
			SET balance = balance - 100 
			WHERE user_id=?`, chatID)

		//fmt.Println("💰 списано 100 ₽")
	}

	state.CurrentObjectID = int(id)

	obj, err := loadObjectByID(int(id))
	if err != nil {
		sendMessage(ctx, api, chatID, "❌ Ошибка загрузки объекта")
		return
	}

	showObject(ctx, api, chatID, obj, getObjectMainKeyboard())

	state.Step = ""
	state.IsEditing = true
}



// =========== Фото ==========

func getPhotoKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}
    // ✅ Готово
    kb.AddRow().
        AddCallback("✅ Готово", schemes.POSITIVE, "photo_done")
    return kb
}








// ===== Гараж =====
func getGarageTypeKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("Капитальный", schemes.DEFAULT, "garage_type_capital").
        AddCallback("Металлический", schemes.DEFAULT, "garage_type_metal")

    kb.AddRow().
        AddCallback("Деревянный", schemes.DEFAULT, "garage_type_wood")

    return kb
}
func formatGarageType(t string) string {
    switch t {
    case "metal":
        return "Металлический"
    case "capital":
        return "Капитальный"
    case "wood":
        return "Деревянный"
    default:
        return t
    }
}
// ===== Тип дома =====
func getHouseTypeKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("Панельный", schemes.DEFAULT, "house_type_panel").
        AddCallback("Кирпичный", schemes.DEFAULT, "house_type_brick")

    kb.AddRow().
        AddCallback("Монолитный", schemes.DEFAULT, "house_type_monolith").
        AddCallback("Блочный", schemes.DEFAULT, "house_type_block")

    kb.AddRow().
        AddCallback("Деревянный", schemes.DEFAULT, "house_type_wood")

    return kb
}

// ===== Окна =====
func getWindowsKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("На улицу", schemes.DEFAULT, "windows_street").
        AddCallback("Во двор", schemes.DEFAULT, "windows_yard")

    return kb
}

// ===== Ремонт =====
func getRepairKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("Требует ремонта", schemes.DEFAULT, "repair_bad").
        AddCallback("Косметический", schemes.DEFAULT, "repair_cosmetic")

    kb.AddRow().
        AddCallback("Капитальный", schemes.DEFAULT, "repair_capital").
        AddCallback("Евроремонт", schemes.DEFAULT, "repair_euro")

    kb.AddRow().
        AddCallback("Дизайнерский", schemes.DEFAULT, "repair_design")

    return kb
}

// ===== Тип продажи =====
func getSaleTypeKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("Свободная", schemes.DEFAULT, "sale_type_free").
        AddCallback("Аукцион", schemes.DEFAULT, "sale_type_auction")

    kb.AddRow().
        AddCallback("Ипотека", schemes.DEFAULT, "sale_type_mortgage")

    return kb
}

// ===== Тип комнат =====
func getRoomTypeKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("Изолированные", schemes.DEFAULT, "room_type_isolated").
        AddCallback("Смежные", schemes.DEFAULT, "room_type_shared")

    kb.AddRow().
        AddCallback("Проходные", schemes.DEFAULT, "room_type_walk")

    return kb
}

// ===== Санузел =====
func getBathroomKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("Совмещенный", schemes.DEFAULT, "bathroom_combined").
        AddCallback("Раздельный", schemes.DEFAULT, "bathroom_separate")

    return kb
}

// ===== Балкон =====
func getBalconyKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("Нет", schemes.DEFAULT, "balcony_none").
        AddCallback("Балкон", schemes.DEFAULT, "balcony_yes")

    kb.AddRow().
        AddCallback("Лоджия", schemes.DEFAULT, "balcony_loggia")

    return kb
}

// ===== Охрана =====
func getSecurityKeyboard() *maxbot.Keyboard {
    kb := &maxbot.Keyboard{}

    kb.AddRow().
        AddCallback("Да", schemes.DEFAULT, "security_yes").
        AddCallback("Нет", schemes.DEFAULT, "security_no")

    return kb
}
func formatSecurity(s string) string {
    switch s {
    case "yes":
        return "Есть"
    case "no":
        return "Нет"
    default:
        return ""
    }
}

















	
	





// ================= ПРИВЕТСТВИЕ =================

func sendWelcome(ctx context.Context, api *maxbot.Api, chatID int64) {
	msg := maxbot.NewMessage()
	msg.SetChat(chatID)

	photo, err := api.Uploads.UploadPhotoFromFile(ctx, "1.png")
	if err != nil {
		log.Println("Ошибка UploadPhotoFromFile:", err)
		return
	}
	msg.AddPhoto(photo)

	msg.SetText(`🏠 Добро пожаловать в бот недвижимости!

	Здесь ты можешь:
	• 🛒 Купить недвижимость
	• 💰 Продать
	• 🔑 Снять в аренду
	• 📦 Сдать свою

	⚡ Всё просто:
	1. Создаёшь анкету
	2. Выбираешь нужное действие
	3. Находишь предложения или размещаешь своё

	🤝 Общайся напрямую без посредников

	🚀 Начни сейчас — это займёт меньше минуты`)

	keyboard := api.Messages.NewKeyboardBuilder()
	keyboard.AddRow().
		AddCallback("Создать анкету", schemes.POSITIVE, "start_profile")

	msg.AddKeyboard(keyboard)

	api.Messages.Send(ctx, msg)
}









// ================== START ==================

func commonStartHandler(ctx context.Context, api *maxbot.Api, chatID int64) {
	//fmt.Println("[START]", chatID)

	// 🔍 проверяем есть ли профиль
	profile, err := loadProfileFromDB(chatID)
	if err != nil {
		//fmt.Println("Ошибка загрузки профиля:", err)
	}

	// ❌ ЕСЛИ НЕТ ПРОФИЛЯ → welcome
	if profile == nil {
		sendWelcome(ctx, api, chatID)
		return
	}

	// ✅ ЕСЛИ ЕСТЬ → сразу меню
	sendMainMenu(ctx, api, chatID)
}


// ================== ВЫБОР ПОЛА ==================

// Клавиатура выбора пола
func genderKeyboard(api *maxbot.Api, chatID int64, prompt string) {
	kb := api.Messages.NewKeyboardBuilder()

	kb.AddRow().
		AddCallback("👨 Мужской", schemes.POSITIVE, "gender_m").
		AddCallback("👩 Женский", schemes.POSITIVE, "gender_f")

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText(prompt).
		AddKeyboard(kb)

	api.Messages.Send(context.Background(), msg)
}

// Обработка выбора пола
func processGenderSelection(ctx context.Context, api *maxbot.Api, chatID int64, payload string) bool {
	state := users[chatID]
	if state == nil {
		return false
	}

	switch payload {
	case "gender_m":
		state.Gender = "М"
	case "gender_f":
		state.Gender = "Ж"
	default:
		return false
	}

	return true
}




















// ================= УНИВЕРСАЛЬНЫЙ ВЫБОР ГОРОДА =================
// ================= ГОРОДА =================

// sendCitySelection — показывает список городов по введённому тексту
func sendCitySelection(api *maxbot.Api, chatID int64, text string, limit int) {

    //fmt.Println("🔥 CITY INPUT TRIGGERED зашел в sendCitySelection:")

    text = strings.TrimSpace(text)

    // Минимум 2 символа
    r := []rune(text)
    if len(r) < 2 {
        sendMessage(context.Background(), api, chatID, "Введите название города минимум 2 символа")
        return
    }

    // Проверка базы
    if geoDB == nil {
        sendMessage(context.Background(), api, chatID, "Ошибка базы городов")
        return
    }

    // Формируем поиск (первая буква заглавная)
    searchText := strings.ToUpper(string(r[0])) + strings.ToLower(string(r[1:])) + "%"

    rows, err := geoDB.Query(`
        SELECT TRIM(name), TRIM(region), TRIM(tz)
        FROM geo
        WHERE LOWER(name) LIKE ? COLLATE NOCASE
        ORDER BY name
        LIMIT ?
    `, searchText, limit)
    if err != nil {
        sendMessage(context.Background(), api, chatID, "Ошибка поиска города")
        return
    }
    defer rows.Close()

    // Локальная структура
    type City struct {
        Name, Region, Timezone string
    }

    var cities []City
    seen := map[string]bool{}

    // Читаем города и убираем дубликаты
    for rows.Next() {
        var name, region, timezone string
        if err := rows.Scan(&name, &region, &timezone); err != nil {
            continue
        }

        key := strings.ToLower(name) + "_" + strings.ToLower(region)
        if seen[key] {
            continue
        }
        seen[key] = true

        cities = append(cities, City{name, region, timezone})
    }

    // Если ничего не нашли
    if len(cities) == 0 {
        sendMessage(context.Background(), api, chatID, "Города не найдены")
        return
    }

    // ===== Клавиатура =====
    keyboard := api.Messages.NewKeyboardBuilder()

    for i, c := range cities {
        if i >= 5 {
            break
        }

        region := c.Region
        if region == "" {
            region = "-"
        }

        callback := fmt.Sprintf("city_%s_%s",
            strings.ReplaceAll(c.Name, " ", "_"),
            strings.ReplaceAll(region, " ", "_"),
        )

        keyboard.AddRow().AddCallback(
            fmt.Sprintf("%s (%s)", c.Name, region),
            schemes.DEFAULT,
            callback,
        )
    }

    // Отправка
    msg := maxbot.NewMessage()
    msg.SetChat(chatID)
    msg.SetText("Выберите город:")
    msg.AddKeyboard(keyboard)

    _ = api.Messages.Send(context.Background(), msg)
}


// processCitySelection — обработка выбора города
func processCitySelection(ctx context.Context, api *maxbot.Api, chatID int64, payload string, state *UserState) bool {
    
    // ===== Нажали кнопку города =====
    if strings.HasPrefix(payload, "city_") {

        parts := strings.SplitN(payload[len("city_"):], "_", 2)
        if len(parts) != 2 {
            return false
        }

        city := strings.ReplaceAll(parts[0], "_", " ")
        region := strings.ReplaceAll(parts[1], "_", " ")

        // Получаем таймзону
        var tz string
        row := geoDB.QueryRow(`SELECT tz FROM geo WHERE name = ? AND region = ?`, city, region)
        _ = row.Scan(&tz)

        // Сохраняем в state
        state.City = city
        state.Region = region
        state.Tz = tz

        return true
    }

    // ===== Ввели текст (поиск города) =====
    if strings.TrimSpace(payload) != "" {
        sendCitySelection(api, chatID, strings.TrimSpace(payload), 5)
        return false
    }

    //fmt.Println("✅ ГОРОД УСТАНОВЛЕН:", state.City, state.Region)

    return false
}




func sendMessage(ctx context.Context, api *maxbot.Api, chatID int64, text string) {
	api.Messages.Send(ctx,
		maxbot.NewMessage().
			SetChat(chatID).
			SetText(text),
	)
}












// ================== ИНИЦИАЛИЗАЦИЯ БАЗЫ ==================
func initDB() {
	var err error

	db, err = sql.Open("sqlite3", DB_FILE)
	if err != nil {
		log.Fatal(err)
	}

	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(5)

	if err = db.Ping(); err != nil {
		log.Fatal(err)
	}

	db.Exec("PRAGMA journal_mode=WAL;")
	db.Exec("PRAGMA busy_timeout=5000;")

	//fmt.Println("📂 DB PATH INIT:", DB_FILE)

	// ===== USERS =====
	_, err = db.Exec(`
	CREATE TABLE IF NOT EXISTS users (
		user_id INTEGER PRIMARY KEY,

		name TEXT,
		gender TEXT,
		city TEXT,
		region TEXT,

		tz TEXT,
		phone TEXT,
		max TEXT,
		photo_url TEXT,

		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

		filter_city TEXT,
		filter_region TEXT,

		last_activity INTEGER DEFAULT 0,

		balance BIGINT NOT NULL DEFAULT 0,
		free_ads INTEGER NOT NULL DEFAULT 0,
		is_premium INTEGER DEFAULT 0
	)
	`)
	if err != nil {
		log.Fatal("❌ Ошибка создания users:", err)
	}

	// ===== OBJECTS =====
	_, err = db.Exec(`
	CREATE TABLE IF NOT EXISTS objects (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		owner_id INTEGER,

		action TEXT,
		category TEXT,

		city TEXT,
		region TEXT,
		street TEXT,
		house TEXT,
		apartment TEXT,

		rooms INTEGER,
		area_total REAL,
		area_kitchen REAL,
		area_living REAL,

		floor INTEGER,
		floors_total INTEGER,

		house_type TEXT,
		year_built INTEGER,

		sale_type TEXT,
		repair TEXT,
		bathroom TEXT,
		balcony TEXT,
		windows TEXT,
		room_type TEXT,
		
		house_number TEXT,
        apartment_number TEXT,
        garage_type TEXT,
    
		price INTEGER,

		security TEXT,
		land_area REAL,

		description TEXT,
		
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	)
	`)
	if err != nil {
		log.Fatal("❌ Ошибка создания objects:", err)
	}

	// ===== PHOTOS =====
	_, err = db.Exec(`
	CREATE TABLE IF NOT EXISTS object_photos (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		object_id INTEGER,
		photo_token TEXT,
		FOREIGN KEY(object_id) REFERENCES objects(id) ON DELETE CASCADE
	)
	`)
	if err != nil {
		log.Fatal("❌ Ошибка создания object_photos:", err)
	}
	
    // ======= Таблица платежей ========
	_, err = db.Exec(`
	CREATE TABLE IF NOT EXISTS payments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		chat_id INTEGER NOT NULL,
		payment_id TEXT NOT NULL,

		amount INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'pending',
		days INTEGER DEFAULT 0,

		provider TEXT DEFAULT 'yookassa',

		created_at INTEGER DEFAULT (strftime('%s','now'))
	)
	`)
	if err != nil {
		log.Fatal("❌ Ошибка создания payments:", err)
	}
	


	// ===== ИНДЕКСЫ (очень важно) =====
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_objects_owner ON objects(owner_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_objects_action ON objects(action)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_objects_category ON objects(category)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_payments_status ON payments(status)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_payments_payment_id ON payments(payment_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_payments_chat_id ON payments(chat_id)`)


	fmt.Println("✅ Таблицы готовы")
}



// ================== ЗАГРУЗКА ПРОФИЛЯ ==================
func loadProfileFromDB(userID int64) (*UserState, error) {
	if db == nil {
		return nil, fmt.Errorf("db не инициализирована")
	}

	row := db.QueryRow(`
		SELECT name, gender, city, region, tz, phone, max, photo_url, filter_city, filter_region
		FROM users
		WHERE user_id = ?
	`, userID)

	state := &UserState{
		ChatID: userID,
	}

	var filterCity sql.NullString
	var filterRegion sql.NullString

	err := row.Scan(
		&state.Name,
		&state.Gender,
		&state.City,
		&state.Region,
		&state.Tz,
		&state.Phone,
		&state.Max,
		&state.PhotoURL,
		&filterCity,
		&filterRegion,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	// конвертация NULL → string
	if filterCity.Valid {
		state.FilterCity = filterCity.String
	} else {
		state.FilterCity = ""
	}

	if filterRegion.Valid {
		state.FilterRegion = filterRegion.String
	} else {
		state.FilterRegion = ""
	}

	return state, nil
}

// ================== СОХРАНЕНИЕ ВСЕГО ПРОФИЛЯ ==================
func saveProfileToDB(state *UserState) error {
	if db == nil {
		return fmt.Errorf("db не инициализирована")
	}

	row := db.QueryRow("SELECT user_id FROM users WHERE user_id = ?", state.ChatID)
	var id int64
	err := row.Scan(&id)
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	if err == sql.ErrNoRows {
		// Новый пользователь
		_, err = db.Exec(`
			INSERT INTO users(user_id, name, gender, city, region, tz, phone, max, photo_url)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, state.ChatID, state.Name, state.Gender, state.City, state.Region, state.Tz, state.Phone, state.Max, state.PhotoURL)
	} else {
		// Обновляем существующего
		_, err = db.Exec(`
			UPDATE users
			SET name=?, gender=?, city=?, region=?, tz=?, phone=?, max=?, photo_url=?, step=?
			WHERE user_id=?
		`, state.Name, state.Gender, state.City, state.Region, state.Tz, state.Phone, state.Max, state.PhotoURL, state.ChatID)
	}

	return err
}

// ================== СОХРАНЕНИЕ ОТДЕЛЬНОГО ПОЛЯ ==================
func saveProfileField(userID int64, field string, value any) error {
	if db == nil {
		return fmt.Errorf("db не инициализирована")
	}

	allowedFields := map[string]bool{
		"name": true, "gender": true, "city": true, "region": true,
		"tz": true, "phone": true, "max": true, "photo_url": true,
		"filter_city": true, "filter_region": true,
	}

	if !allowedFields[field] {
		return fmt.Errorf("недопустимое поле: %s", field)
	}

	_, err := db.Exec(fmt.Sprintf("UPDATE users SET %s = ? WHERE user_id = ?", field), value, userID)
	return err
}


func createProfile(userID int64) (*UserState, error) {
	if db == nil {
		return nil, fmt.Errorf("db не инициализирована")
	}

	// Проверяем, есть ли пользователь
	row := db.QueryRow("SELECT user_id FROM users WHERE user_id = ?", userID)
	var id int64
	err := row.Scan(&id)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}

	state := &UserState{
		ChatID: userID, // именно тут присваиваем реальный user_id
	}

	if err == sql.ErrNoRows {
		// Новый пользователь — вставляем
		_, err = db.Exec(`
			INSERT INTO users(user_id, name, gender, city, region, tz, phone, max, photo_url, step)
			VALUES (?, "", "", "", "", "", "", "", "", "")
		`, userID)
		if err != nil {
			return nil, err
		}
	} else {
		// Уже есть — просто загружаем
		state, _ = loadProfileFromDB(userID)
	}

	return state, nil
}


//==========================Объект

// ====================== СОХРАНЕНИЕ ОБЪЕКТА ======================
func saveObjectToDB(chatID int64, state *UserState) int64 {
    // Вставка объекта в таблицу objects
    res, err := db.Exec(`
        INSERT INTO objects (
            owner_id, action, category,
            city, region, street, house, apartment,
            rooms, area_total, area_kitchen, area_living,
            floor, floors_total,
            house_type, year_built,
            sale_type, repair, bathroom, balcony, windows, room_type,
            price, security, land_area,
            house_number, apartment_number, garage_type,
            description
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `,
        chatID,
        state.ObjAction,
        state.ObjCategory,
        state.City,
        state.Region,
        state.ObjStreet,
        state.ObjHouse,
        state.ObjApartment,
        state.ObjRooms,
        state.ObjAreaTotal,
        state.ObjAreaKitchen,
        state.ObjAreaLiving,
        state.ObjFloor,
        state.ObjFloorsTotal,
        state.ObjHouseType,
        state.ObjYearBuilt,
        state.ObjSaleType,
        state.ObjRepair,
        state.ObjBathroom,
        state.ObjBalcony,
        state.ObjWindows,
        state.ObjRoomType,
        int(state.ObjPrice),        // кастим float64 -> int для базы
        state.ObjSecurity,
        state.ObjLandArea,          // float64, совпадает с REAL
        state.ObjHouseNumber,
        state.ObjApartmentNumber,
        state.ObjGarageType,
        derefString(state.ObjDescription), // безопасно для nil
    )

    if err != nil {
        //fmt.Println("❌ saveObjectToDB error:", err)
        return 0
    }

    // Получаем ID вставленного объекта
    objectID, _ := res.LastInsertId()

    // Сохраняем фото объекта в отдельную таблицу
    for _, token := range state.ObjPhotos {
        _, _ = db.Exec(`INSERT INTO object_photos (object_id, photo_token) VALUES (?, ?)`, objectID, token)
    }

    // Очищаем временные данные
    state.ObjPhotos = nil

    return objectID
}

func derefString(s *string) string {
    if s == nil {
        return ""
    }
    return *s
}

func saveObject(state *UserState) *Object {
    obj := &Object{
        City:        state.City,
        Street:      state.ObjStreet,
        House:       state.ObjHouseNumber,
        Apartment:   state.ObjApartmentNumber,
        Rooms:       state.ObjRooms,
        AreaTotal:   state.ObjAreaTotal,
        AreaKitchen: state.ObjAreaKitchen,
        AreaLiving:  state.ObjAreaLiving,
        Floor:       state.ObjFloor,
        FloorsTotal: state.ObjFloorsTotal,
        RoomType:    state.ObjRoomType,
        Bathroom:    state.ObjBathroom,
        Balcony:     state.ObjBalcony,
        Windows:     state.ObjWindows,
        Repair:      state.ObjRepair,
        SaleType:    state.ObjSaleType,
        HouseType:   state.ObjHouseType,
        YearBuilt:   state.ObjYearBuilt,
        Security:    state.ObjSecurity,
        LandArea:    state.ObjLandArea,
        Price:       state.ObjPrice,
        Description: "",
        Photos:      state.ObjPhotos,
        Category:    state.ObjCategory,
        Action:      state.ObjAction,
    }

    if state.ObjDescription != nil {
        obj.Description = *state.ObjDescription
    }

    return obj
}
// ====================== ОБНОВЛЕНИЕ ОДНОГО ПОЛЯ ======================
func updateObjectField(objID int, field string, value interface{}) {
    db, err := sql.Open("sqlite3", DB_FILE)
    if err != nil {
        fmt.Println("[ERROR] DB:", err)
        return
    }
    defer db.Close()

    // защита от SQL-инъекций
    allowed := map[string]bool{
        "city": true,
        "region": true,
        "street": true,
        "house": true,
        "apartment": true,
        "rooms": true,
        "area_total": true,
        "area_kitchen": true,
        "area_living": true,
        "floor": true,
        "floors_total": true,
        "house_type": true,
        "year_built": true,
        "sale_type": true,
        "repair": true,
        "bathroom": true,
        "balcony": true,
        "windows": true,
        "room_type": true,
        "garage_type": true,
        "price": true,
        "security": true,
        "land_area": true,
        "description": true,
    }

    if !allowed[field] {
        fmt.Println("❌ запрещённое поле:", field)
        return
    }

    query := fmt.Sprintf("UPDATE objects SET %s = ? WHERE id = ?", field)

    _, err = db.Exec(query, value, objID)
    if err != nil {
        fmt.Println("❌ updateObjectField:", err)
    } else {
        fmt.Printf("✅ Обновлено %s = %v (objID=%d)\n", field, value, objID)
    }
}


// Загрузка объекта
func loadObjectFromDB(action, category string) (*Object, error) {
	obj := &Object{}

	fmt.Println("=== ВСЕ ОБЪЕКТЫ ===")
	allObjs, _ := allObjectsFromDB()
	for _, o := range allObjs {
		fmt.Println(o.OwnerID, o.Action, o.Category)
	}

	err := db.QueryRow(`
		SELECT id, owner_id, action, category,

			   city, region, street, house, apartment,

			   rooms, area_total, area_kitchen, area_living,
			   floor, floors_total,

			   house_type, year_built,

			   sale_type, repair, bathroom, balcony, windows, room_type,

			   price, security, land_area,

			   description

		FROM objects
		WHERE action = ? AND category = ?
		LIMIT 1
	`, action, category).Scan(
		&obj.ID, &obj.OwnerID, &obj.Action, &obj.Category,

		&obj.City, &obj.Region, &obj.Street, &obj.House, &obj.Apartment,

		&obj.Rooms, &obj.AreaTotal, &obj.AreaKitchen, &obj.AreaLiving,
		&obj.Floor, &obj.FloorsTotal,

		&obj.HouseType, &obj.YearBuilt,

		&obj.SaleType, &obj.Repair, &obj.Bathroom, &obj.Balcony, &obj.Windows, &obj.RoomType,

		&obj.Price, &obj.Security, &obj.LandArea,

		&obj.Description,
	)

	if err != nil {
		return nil, err
	}

	// 📸 Загружаем фото (до 25)
	rows, _ := db.Query(`
        SELECT photo_token FROM object_photos 
        WHERE object_id = ? 
        LIMIT 25
    `, obj.ID)
	defer rows.Close()

	for rows.Next() {
		var token string
		rows.Scan(&token)
		obj.Photos = append(obj.Photos, token)
	}

	return obj, nil
}

// ===================== ВСЕ ОБЪЕКТЫ ИЗ БАЗЫ =====================
func allObjectsFromDB() ([]*Object, error) {
	rows, err := db.Query(`
		SELECT id, owner_id, action, category,
		       rooms, area_total, area_kitchen, area_living,
		       floor, floors_total, price,
		       city, region, district, address,
		       description, house_type, year_built
		FROM objects
		ORDER BY id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var objects []*Object

	for rows.Next() {
		obj := &Object{}
		err := rows.Scan(
			&obj.ID, &obj.OwnerID, &obj.Action, &obj.Category,
			&obj.Rooms, &obj.AreaTotal, &obj.AreaKitchen, &obj.AreaLiving,
			&obj.Floor, &obj.FloorsTotal, &obj.Price,
			&obj.City, &obj.Region, &obj.Street, &obj.House, &obj.Apartment,
			&obj.Description, &obj.HouseType, &obj.YearBuilt,
		)
		if err != nil {
			continue
		}
		objects = append(objects, obj)
	}

	return objects, nil
}


// Загружаем все объекты текущего пользователя по действию
func loadUserObjects(ownerID int64, action, category string) ([]*Object, error) {

	//fmt.Println("\n==============================")
	//fmt.Println("🔥 loadUserObjects START")
	//fmt.Println("🔥 ownerID:", ownerID)
	//fmt.Println("🔥 action:", action)
	//fmt.Println("🔥 category:", category)

	rows, err := db.Query(`
		SELECT id, owner_id, action, category,
		       rooms, area_total, area_kitchen, area_living,
		       floor, floors_total, price,
		       city, region, street, house, apartment,
		       description, house_type, year_built,
		       sale_type, repair, bathroom, balcony, windows, room_type,
		       security, land_area
		FROM objects
		WHERE owner_id = ? AND action = ? AND category = ?
		ORDER BY id DESC
	`, ownerID, action, category)

	if err != nil {
		fmt.Println("❌ DB QUERY ERROR:", err)
		return nil, err
	}
	defer rows.Close()

	var objects []*Object
	count := 0

	for rows.Next() {

		obj := &Object{}

		err := rows.Scan(
			&obj.ID,
			&obj.OwnerID,
			&obj.Action,
			&obj.Category,

			&obj.Rooms,
			&obj.AreaTotal,
			&obj.AreaKitchen,
			&obj.AreaLiving,

			&obj.Floor,
			&obj.FloorsTotal,
			&obj.Price,

			&obj.City,
			&obj.Region,
			&obj.Street,
			&obj.House,
			&obj.Apartment,

			&obj.Description,
			&obj.HouseType,
			&obj.YearBuilt,

			&obj.SaleType,
			&obj.Repair,
			&obj.Bathroom,
			&obj.Balcony,
			&obj.Windows,
			&obj.RoomType,

			&obj.Security,
			&obj.LandArea,
		)

		if err != nil {
			fmt.Println("❌ SCAN ERROR:", err)
			continue
		}

		// ================== ЗАГРУЗКА ФОТО (ВАЖНО БЕЗ DEFER В ЦИКЛЕ) ==================
		photoRows, err := db.Query(`
			SELECT photo_token FROM object_photos WHERE object_id = ?
		`, obj.ID)

		if err == nil {
			for photoRows.Next() {
				var token string
				if err := photoRows.Scan(&token); err == nil {
					obj.Photos = append(obj.Photos, token)
				}
			}
			photoRows.Close()
		}

		objects = append(objects, obj)
		count++
	}

	return objects, nil
}


// ====================== ЗАГРУЗКА ОБЪЕКТА С ФОТО
func loadObjectByID(id int) (*Object, error) {
    obj := &Object{}

    err := db.QueryRow(`
        SELECT id, owner_id, action, category,

               city, region, street, house, apartment,

               rooms, area_total, area_kitchen, area_living,

               floor, floors_total,

               house_type, year_built,

               sale_type, repair, bathroom, balcony, windows, room_type,

               price, security, land_area,

               description
        FROM objects WHERE id = ?
    `, id).Scan(
        &obj.ID, &obj.OwnerID, &obj.Action, &obj.Category,

        &obj.City, &obj.Region, &obj.Street, &obj.House, &obj.Apartment,

        &obj.Rooms, &obj.AreaTotal, &obj.AreaKitchen, &obj.AreaLiving,

        &obj.Floor, &obj.FloorsTotal,

        &obj.HouseType, &obj.YearBuilt,

        &obj.SaleType, &obj.Repair, &obj.Bathroom, &obj.Balcony, &obj.Windows, &obj.RoomType,

        &obj.Price, &obj.Security, &obj.LandArea,

        &obj.Description,
    )

    if err != nil {
        return nil, err
    }

    // фото
    rows, _ := db.Query(`SELECT photo_token FROM object_photos WHERE object_id = ?`, id)
    defer rows.Close()

    for rows.Next() {
        var token string
        rows.Scan(&token)
        obj.Photos = append(obj.Photos, token)
    }

    //fmt.Println("📸 PHOTOS LOADED:", len(obj.Photos), "for object", id)

    return obj, nil
}

//==================сохранение адреса
func saveFullAddress(chatID int64, state *UserState) {

    _, err := db.Exec(`
        UPDATE objects SET
            city = ?,
            region = ?,
            street = ?,
            house = ?,
            apartment = ?
        WHERE id = (
            SELECT id FROM objects
            WHERE owner_id = ?
            ORDER BY id DESC LIMIT 1
        )
    `,
        state.City,
        state.Region,
        state.ObjStreet,
        state.ObjHouseNumber,
        state.ObjApartmentNumber,
        chatID,
    )

    if err != nil {
        //fmt.Println("❌ saveFullAddress error:", err)
    } else {
        //fmt.Println("✅ Адрес обновлён")
    }
}

func updateObjectFieldByID(objectID int, field string, value any) {
    query := fmt.Sprintf("UPDATE objects SET %s = ? WHERE id = ?", field)
    _, err := db.Exec(query, value, objectID)

    if err != nil {
        //fmt.Println("❌ updateObjectField error:", err)
    }
}

func deleteObjectFromDB(chatID int64, objectID int) {
	// удаляем объект (только если владелец совпадает)
	_, err := db.Exec(
		"DELETE FROM objects WHERE id = ? AND owner_id = ?",
		objectID,
		chatID,
	)
	if err != nil {
		return
	}

	// удаляем фотографии объекта
	_, _ = db.Exec(
		"DELETE FROM object_photos WHERE object_id = ?",
		objectID,
	)
}



////====================Админ панель
func showAdmin(ctx context.Context, api *maxbot.Api, chatID int64) {
	ShowAdminPanel(ctx, api, chatID)
}

func ShowAdminPanel(ctx context.Context, api *maxbot.Api, chatID int64) {


	stats := GetStats()
//fmt.Println("ONLINE:", getOnlineCount())
	text := fmt.Sprintf(
		"📊 <b>Админ-панель</b>\n\n"+
			"👥 <b>Пользователи</b>\n"+
			"• Всего: %d\n"+
			"• Мужчин: %d\n"+
			"• Женщин: %d\n\n"+

			"💎 <b>Сделки</b>\n"+
			"• Куплено: %d\n\n"+

			"📦 <b>Объявления</b>\n"+
			"• Всего: %d\n\n"+

			"📤 <b>Продажа</b>\n"+
			"• Всего: %d\n"+
			"• Квартир: %d\n"+
			"• Домов: %d\n"+
			"• Гаражей: %d\n"+
			"• Участков: %d\n"+
			"• Коммерция: %d\n\n"+

			"📥 <b>Аренда</b>\n"+
			"• Всего: %d\n"+
			"• Квартир: %d\n"+
			"• Домов: %d\n"+
			"• Гаражей: %d\n"+
			"• Участков: %d\n"+
			"• Коммерция: %d\n\n"+

			"🟢 Онлайн: %d\n",

		stats.UsersTotal,
		stats.Males,
		stats.Females,

		stats.BoughtTotal,

		stats.ObjectsTotal,

		stats.SellTotal,
		stats.SellKvartira,
		stats.SellHouse,
		stats.SellGarage,
		stats.SellLand,
		stats.SellCommercial,

		stats.RentTotal,
		stats.RentKvartira,
		stats.RentHouse,
		stats.RentGarage,
		stats.RentLand,
		stats.RentCommercial,

		stats.Online,
	)

	kb := &maxbot.Keyboard{}
	kb.AddRow().AddCallback("🔄 Обновить", schemes.DEFAULT, "admin_refresh")
	kb.AddRow().AddCallback("⬅ Назад", schemes.DEFAULT, "main_menu")

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText(text).
		SetFormat("html").
		AddKeyboard(kb)

	err := api.Messages.Send(ctx, msg)
	if err != nil {
		//fmt.Println("❌ admin send error:", err)
	}
}

//олайн функция

// Обновление last_activity для пользователя
func updateLastActivity(userID int64) {
    now := time.Now().Unix()

    db.Exec(
        "UPDATE users SET last_activity=? WHERE user_id=?",
        now,
        userID,
    )
}

// Старт апдейтера last_activity онлайн
func startActivityUpdater() {
    for {
        now := time.Now().Unix()

        for userID, last := range lastActivity {
            if now-last > 180 { // 5 минут
                delete(lastActivity, userID)
            }
        }

        time.Sleep(60 * time.Second)
    }
}

func getOnlineCount() int {
    return len(lastActivity)
}

//Статистика
func GetStats() Stats {

    now := time.Now().Unix()

	var s Stats

	db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&s.UsersTotal)

	db.QueryRow(`SELECT COUNT(*) FROM users WHERE gender='М'`).Scan(&s.Males)
	db.QueryRow(`SELECT COUNT(*) FROM users WHERE gender='Ж'`).Scan(&s.Females)

	db.QueryRow(`SELECT COUNT(*) FROM objects`).Scan(&s.ObjectsTotal)

	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='buy'`).Scan(&s.BoughtTotal)

	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='sell'`).Scan(&s.SellTotal)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='sell' AND category='kvartira'`).Scan(&s.SellKvartira)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='sell' AND category='house'`).Scan(&s.SellHouse)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='sell' AND category='garage'`).Scan(&s.SellGarage)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='sell' AND category='land'`).Scan(&s.SellLand)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='sell' AND category='commercial'`).Scan(&s.SellCommercial)

	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='rent_out'`).Scan(&s.RentTotal)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='rent_out' AND category='kvartira'`).Scan(&s.RentKvartira)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='rent_out' AND category='house'`).Scan(&s.RentHouse)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='rent_out' AND category='garage'`).Scan(&s.RentGarage)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='rent_out' AND category='land'`).Scan(&s.RentLand)
	db.QueryRow(`SELECT COUNT(*) FROM objects WHERE action='rent_out' AND category='commercial'`).Scan(&s.RentCommercial)

	// Онлайн (last_activity за 5 минут)
	db.QueryRow("SELECT COUNT(*) FROM users WHERE last_activity>? ", now-300).Scan(&s.Online)
	

	return s
}





//============Оплата
//проверка сколько объектов


func getBalanceKeyboard() *maxbot.Keyboard {
	kb := &maxbot.Keyboard{}

	kb.AddRow().
		AddCallback("💳 Пополнить", schemes.POSITIVE, "balance_add")

	kb.AddRow().
		AddCallback("📄 Условия оферты", schemes.DEFAULT, "show_offer")

	kb.AddRow().
		AddCallback("⬅️ Назад", schemes.DEFAULT, "main_menu")

	return kb
}

const BALANS_TEXT = `Пополняя баланс вы соглашаетесь с условиями оферты.

📄 Исполнитель услуг:
Индивидуальный предприниматель
Мерзляков Алексей Владимирович
ИНН: 420105283818
ОГРНИП: 324420500025722

💳 Оплата производится в форме предоплаты.
🔁 Возврат средств не производится, за исключением случаев невозможности оказания услуги по техническим причинам.

📦 Тарифы пополнения:
• 1 объявление — 100 ₽
`
///условия оферты
const OFFER_TEXT = `📄 *ПУБЛИЧНАЯ ОФЕРТА*

Настоящая публичная оферта (далее — Оферта) устанавливает условия предоставления услуг по размещению рекламы (далее — Услуги) индивидуальным предпринимателем (далее — Исполнитель).
Оферта является предложением заключить договор на условиях, изложенных ниже.

*1. Предмет договора*
1.1. Исполнитель обязуется предоставить Пользователю доступ к Услугам размещение рекламы о продаже либо сдачи объекта недвижимости, а Пользователь обязуется оплатить на условиях, изложенных в настоящей Оферте.

1.2. Услуги включают в себя:
• Размещение объекта недвижимости продаже либо сдачи в системе бота

*2. Стоимость и порядок оплаты*
2.1. Стоимость подписки:
• 1 объект — 100 ₽  

2.2. Оплата производится в форме предоплаты.
Возврат средств не осуществляется, за исключением случаев, предусмотренных законодательством РФ.

*3. Условия использования*
3.1. Пользователь обязуется соблюдать нормы этики и морали, не распространять спам и не нарушать права других пользователей.

*4. Ограничения без подписки*
4.1. Пользователи без оплаты могут размещать 1 объект в каждой категории.

*5. Конфиденциальность*
5.1. Исполнитель обеспечивает защиту персональных данных в соответствии с законодательством РФ.

*6. Заключительные положения*
6.1. Оферта вступает в силу с момента её акцепта Пользователем.

📄 *Исполнитель услуг:*
ИП Мерзляков Алексей Владимирович  
ИНН: 420105283818  
ОГРНИП: 324420500025722
`

func balance_offer_keyboard() *maxbot.Keyboard {
	kb := &maxbot.Keyboard{}
	kb.AddRow().AddCallback("✅ Согласен", schemes.DEFAULT, "offer_accept")
	kb.AddRow().AddCallback("❌ Не согласен", schemes.DEFAULT, "offer_decline")
	return kb
}



// Создаём платёж через YooKassa и возвращаем URL
func createYooKassaPayment(amount int, description string, chatID int64, days int) (*PaymentResponse, error) {
	url := "https://api.yookassa.ru/v3/payments"

	data := map[string]interface{}{
		"amount": map[string]interface{}{
			"value":    fmt.Sprintf("%.2f", float64(amount)),
			"currency": "RUB",
		},
		"confirmation": map[string]interface{}{
			"type":       "redirect",
			"return_url": "RETURN_URL", // можно любой
		},
		"capture": true,
		"description": description,
		"metadata": map[string]interface{}{
			"chat_id": chatID,
			"days":    days,
		},
	}

	bodyBytes, _ := json.Marshal(data)

	req, _ := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))

	auth := base64.StdEncoding.EncodeToString([]byte(YOOKASSA_SHOP_ID + ":" + YOOKASSA_SECRET_KEY))
	req.Header.Set("Authorization", "Basic "+auth)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotence-Key", fmt.Sprintf("%d_%d", chatID, time.Now().Unix()))

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	//fmt.Println("[YOOKASSA CREATE]:", string(respBody))

	var payment PaymentResponse
	err = json.Unmarshal(respBody, &payment)
	if err != nil {
		return nil, err
	}
	
	if payment.Confirmation.URL == "" {
	    return nil, fmt.Errorf("платеж создан, но нет confirmation_url")
    }

	return &payment, nil
}





// ===== Проверка статуса платежей =====
// ================== ЧАСТЬ: POLL ПЛАТЕЖЕЙ ==================
func pollPaymentsYooKassa(api *maxbot.Api) {
	for {

		rows, err := db.Query(`
			SELECT id, chat_id, payment_id, amount
			FROM payments
			WHERE status='pending'
		`)
		if err != nil {
			time.Sleep(30 * time.Second)
			continue
		}

		for rows.Next() {
			var id int
			var chatID int64
			var paymentID string
			var amount int

			if err := rows.Scan(&id, &chatID, &paymentID, &amount); err != nil {
				continue
			}

			status := checkPaymentStatus(paymentID)

			if status == "pending" {
				continue
			}

			if status == "canceled" {
				db.Exec(`UPDATE payments SET status='canceled' WHERE id=?`, id)
				continue
			}

			if status == "succeeded" {

				// статус
				if _, err := db.Exec(`
					UPDATE payments 
					SET status='succeeded' 
					WHERE id=?`, id); err != nil {
					continue
				}

				// баланс
				if _, err := db.Exec(`
					UPDATE users 
					SET balance = balance + ? 
					WHERE user_id=?`,
					amount, chatID,
				); err != nil {
					continue
				}

				// состояние пользователя
				state := users[chatID]
				if state == nil {
					state = &UserState{ChatID: chatID}
					users[chatID] = state
				}

				// сообщение
				msg := maxbot.NewMessage().
					SetChat(chatID).
					SetText(fmt.Sprintf(
						"🎉 Оплата прошла на %d ₽\nМожете размещать объявление\nСпасибо ❤️ за поддержку",
						amount,
					)).
					AddKeyboard(getMainMenuKeyboard(state))

				api.Messages.Send(context.Background(), msg)
			}
		}

		rows.Close()

		// очистка старых
		db.Exec(`
			DELETE FROM payments
			WHERE status='pending'
			AND created_at < strftime('%s','now') - 900
		`)

		time.Sleep(30 * time.Second)
	}
}





func getMainMenuKeyboard(state *UserState) *maxbot.Keyboard {
	kb := &maxbot.Keyboard{}

	// 🏠 основное
	kb.AddRow().
		AddCallback("🏠 Главное меню", schemes.DEFAULT, "main_menu")

	// ➕ создание объявления
	kb.AddRow().
		AddCallback("➕ Разместить объявление", schemes.POSITIVE, "sell_menu")

	// 💰 баланс
	kb.AddRow().
		AddCallback("💰 Баланс", schemes.DEFAULT, "balance_menu")

	// 👤 профиль
	kb.AddRow().
		AddCallback("👤 Профиль", schemes.DEFAULT, "anketa")

	return kb
}

//списание и проверка баланса
func canCreateObject(chatID int64) (bool, string) {

	var balance int
	var freeAds int

	err := db.QueryRow(`
		SELECT balance, free_ads 
		FROM users 
		WHERE user_id=?`,
		chatID,
	).Scan(&balance, &freeAds)

	if err != nil {
		return false, "❌ Ошибка проверки пользователя"
	}

	// 🎁 бесплатное объявление
	if freeAds > 0 {
		db.Exec(`
			UPDATE users 
			SET free_ads = free_ads - 1 
			WHERE user_id=?`, chatID)

		return true, "🎁 Использовано бесплатное размещение"
	}

	// 💰 платное
	if balance < 100 {
		return false, "❌ Недостаточно средств. Пополните баланс"
	}

	// 💸 списываем
	_, err = db.Exec(`
		UPDATE users 
		SET balance = balance - 100 
		WHERE user_id=?`, chatID)

	if err != nil {
		return false, "❌ Ошибка списания"
	}

	return true, "💰 Списано 100 ₽ за размещение"
}



func checkPaymentStatus(paymentID string) string {
	req, _ := http.NewRequest("GET", "https://api.yookassa.ru/v3/payments/"+paymentID, nil)
	req.SetBasicAuth(YOOKASSA_SHOP_ID, YOOKASSA_SECRET_KEY)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		//fmt.Println("YooKassa API error:", err)
		return "error"
	}
	defer resp.Body.Close()

	var result struct {
		Status string `json:"status"`
	}
	err = json.NewDecoder(resp.Body).Decode(&result)
	if err != nil {
		//fmt.Println("YooKassa decode error:", err)
		return "error"
	}

	return result.Status // "pending", "succeeded", "canceled"
}





