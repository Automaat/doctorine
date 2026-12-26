import { locale } from './i18n';

/** Messages the server writes in English, for readers of Polish. */
const polish: Record<string, string> = {
	'Internal Server Error': 'Błąd serwera. Spróbuj ponownie za chwilę',
	'Not authenticated': 'Zaloguj się ponownie',
	'Sign in required': 'Zaloguj się ponownie',
	'Sign in to manage reminders': 'Zaloguj się, aby zarządzać przypomnieniami',
	'Sign in to manage account settings': 'Zaloguj się, aby zarządzać kontem',
	'Invalid username or password': 'Nieprawidłowa nazwa użytkownika lub hasło',
	'Access denied': 'Brak dostępu',
	'Consent required': 'Najpierw włącz zgodę na to źródło',
	'Confirm the signed-in account': 'Potwierdź zalogowane konto',
	'Session check unavailable': 'Nie można teraz sprawdzić sesji',
	'Token is read-only': 'Ten klucz pozwala tylko na odczyt',

	'Invalid JSON body': 'Nieprawidłowe dane formularza',
	'Invalid request': 'Nieprawidłowe dane formularza',
	'Invalid id': 'Nieprawidłowy identyfikator',
	'Invalid client': 'Nieprawidłowe urządzenie',
	'Invalid client grant': 'Nieprawidłowe uprawnienia urządzenia',
	'Invalid consent': 'Nie udało się zmienić zgody',
	'Invalid reporting history': 'Wybierz, od kiedy uwzględniać oceny z Telegrama w raportach',
	'Invalid correction': 'Nieprawidłowa poprawka',
	'Invalid event ID': 'Nieprawidłowe zdarzenie',
	'Invalid event selection or date range': 'Nieprawidłowy wybór zdarzeń lub zakres dat',
	'Invalid status': 'Nieprawidłowy status',
	'Invalid settings': 'Nieprawidłowe ustawienia',
	'Invalid snooze date': 'Wybierz późniejszą datę',
	'Invalid measurement': 'Nieprawidłowy pomiar',
	'Invalid reading ID': 'Nieprawidłowy pomiar',
	'Invalid test_key': 'Nieprawidłowy wskaźnik',
	'Invalid comparison': 'Nieprawidłowe ustawienia porównania',
	'Invalid review request': 'Nieprawidłowe dane oceny',
	'Invalid experiment request': 'Nieprawidłowe dane eksperymentu',
	'Invalid context request': 'Nieprawidłowe dane otoczenia',
	'Invalid journal entry': 'Sprawdź pola wpisu',
	'Invalid journal dates': 'Nieprawidłowy zakres dat',
	'Invalid account': 'Nieprawidłowy numer konta',
	'Account changed': 'Konto się zmieniło. Odśwież stronę',
	'Invalid aggregate query': 'Nieprawidłowe zapytanie o dzienne podsumowania',
	'Invalid aggregate range': 'Nieprawidłowy zakres dat',
	'Invalid profile or account': 'Nieprawidłowy profil lub konto',
	'Invalid outdoor request or date outside the last seven complete days':
		'Wybierz jeden z ostatnich siedmiu pełnych dni',
	'Invalid Telegram action': 'Nieprawidłowe polecenie Telegrama',
	'Invalid Telegram request': 'Nieprawidłowe dane Telegrama',

	'Name is required': 'Podaj nazwę',
	'Name is too long': 'Nazwa jest za długa',
	'Expiry must use RFC3339 or YYYY-MM-DD': 'Podaj prawidłową datę ważności',
	'Expiry must be in the future': 'Data ważności musi być w przyszłości',
	'Scope must be full or read': 'Wybierz zakres dostępu',
	'Unknown time zone': 'Nieznana strefa czasowa',
	'Enter a local start date': 'Podaj datę rozpoczęcia',
	'Enter an effective date': 'Podaj datę zmiany',
	'Frequency is required': 'Podaj częstość',
	'Value is required': 'Podaj wartość',
	'Schedule required': 'Podaj plan',
	'Pause and stop do not take a plan': 'Przerwa i odstawienie nie mają planu',
	'Use pause or stop for a schedule with no servings':
		'Jeśli nie ma porcji, wybierz przerwę lub odstawienie',
	'Day A anchor must be on or before the effective date':
		'Pierwszy dzień A nie może przypadać po dacie zmiany',
	'Enter each named component once per product': 'Wpisz każdy składnik produktu tylko raz',
	'Invalid component amount or unit. Elemental quantities require mass units.':
		'Sprawdź ilość i jednostkę składnika. Czysty pierwiastek wymaga jednostki masy.',
	'Invalid product amount or component count': 'Sprawdź ilość produktu i liczbę składników',
	'Invalid result selection': 'Nieprawidłowy wybór wyników',
	'Invalid cadence or preparation': 'Sprawdź częstość powtórzeń i przygotowanie',
	'Invalid completion date': 'Nieprawidłowa data wykonania',
	'Invalid deferral date': 'Wybierz późniejszy termin',
	'Use distinct test keys without spaces': 'Dodaj każdy wskaźnik tylko raz',
	'Use a valid YYYY-MM-DD date or null for an unknown date': 'Podaj prawidłową datę',
	'Choose valid tests, date and schedule': 'Wybierz wskaźniki, termin i powtarzanie',
	'Choose a page from 1 to 100': 'Wybierz stronę od 1 do 100',
	'Check the timezone and review date': 'Sprawdź datę oceny',
	'Check the cycle dates and required results': 'Sprawdź daty i potrzebne wyniki',
	'Check the latest revision and effective date, then refresh and try again.':
		'Dane się zmieniły. Odśwież stronę i sprawdź datę.',
	'Check the room and dates (1 to 31 days)': 'Sprawdź pokój i daty, od 1 do 31 dni',
	'Check the day, scores and experiment status': 'Sprawdź dzień, oceny i stan eksperymentu',
	'Select a habit, outcome, threshold and time zone': 'Wybierz nawyk, ocenę i próg poprawy',
	'Select a listed routine': 'Wybierz nawyk z listy',
	'Select supported metrics and an IANA timezone': 'Wybierz pomiary i strefę czasową',
	'Select valid dates. Pressure summaries cover up to 31 days.':
		'Wybierz prawidłowe daty. Ciśnienie obejmuje najwyżej 31 dni.',
	'Provide both pressures in mmHg, a time and timezone, and a valid optional pulse and session':
		'Podaj oba ciśnienia w mmHg i godzinę. Sprawdź też tętno i nazwę serii.',
	'Provide from and to as YYYY-MM-DD covering 1 to 31 days': 'Wybierz okres od 1 do 31 dni',
	'Provide 1 to 31 local days': 'Wybierz okres od 1 do 31 dni',
	'This calendar date does not exist in the selected area':
		'Ta data nie istnieje w wybranym miejscu',

	'File is required': 'Wybierz plik',
	'Uploaded file is empty': 'Ten plik jest pusty',
	'Only one file is allowed': 'Dodaj jeden plik naraz',
	'Upload must be multipart and under 50 MB': 'Plik może mieć najwyżej 50 MB',
	'Text extraction failed. Check the page and enter results manually.':
		'Nie udało się odczytać tekstu. Sprawdź stronę i wpisz wyniki ręcznie.',
	'Ambiguous results. Only the first 20 records are shown. No comparison made.':
		'Kilka wyników ma tę samą datę. Pokazano pierwszych 20, bez porównania.',
	'Up to 10 treatment events, most recently recorded or corrected first.':
		'Najwyżej 10 zdarzeń w leczeniu, od ostatnio zapisanych lub poprawionych.',
	'Check numeric values and reference ranges': 'Sprawdź liczby i normy',
	'Confirm each result and its source page': 'Potwierdź każdy wynik i jego stronę w pliku',
	'Select 1–300 results from a PDF': 'Wybierz od 1 do 300 wyników z pliku PDF',
	'Results cannot exceed 300 rows': 'Jedno badanie może mieć najwyżej 300 wyników',
	'Result definition_id must be positive': 'Nieprawidłowy wskaźnik',
	'Result field is too long': 'Jedno z pól wyniku jest za długie',
	'Result name is required': 'Podaj nazwę wyniku',
	'Result status must be unknown, normal, attention, or urgent': 'Wybierz ocenę badania',
	'Result test_key is required': 'Podaj nazwę wyniku',
	'Result test_key must be unique per examination': 'Ten sam wskaźnik jest w badaniu dwa razy',
	'Result test_key must use lowercase letters, numbers, and underscores':
		'Nazwa wyniku zawiera niedozwolone znaki',
	'Result value_prefix must be <, >, <=, or >=': 'Przed liczbą może stać tylko <, >, <= lub >=',
	'Result value_text or value_numeric is required': 'Podaj wartość wyniku',
	'Title is required': 'Podaj nazwę',
	'Title must be 200 characters or fewer': 'Nazwa może mieć najwyżej 200 znaków',
	'Name must be 200 characters or fewer': 'Nazwa może mieć najwyżej 200 znaków',
	'Status must be active, monitoring, or resolved': 'Wybierz status',
	'Status must be requested, completed, or canceled': 'Wybierz status',
	'Weight must be greater than 0': 'Masa musi być większa od zera',
	'Weight must be less than 1000 kg': 'Masa musi być mniejsza niż 1000 kg',
	'Frequency must be 120 characters or fewer': 'Częstość może mieć najwyżej 120 znaków',
	'Value must be 120 characters or fewer': 'Dawka może mieć najwyżej 120 znaków',
	'Ingredient name must be 120 characters or fewer':
		'Nazwa składnika może mieć najwyżej 120 znaków',
	'Purpose must be 1000 characters or fewer': 'Cel może mieć najwyżej 1000 znaków',
	'Use non-negative servings and unique HH:MM times. Leave times empty on days off.':
		'Podaj liczbę porcji od zera wzwyż i różne godziny. W dni przerwy zostaw godziny puste.',
	'Select at most 50 confirmed results': 'Wybierz najwyżej 50 wyników',
	'First action must be start': 'Najpierw dodaj plan',
	'Unknown schedule action': 'Nieznana zmiana planu',
	'Set reminder consent when editing a review': 'Wybierz, czy przypominać o ocenie',
	'Enter a treatment name of up to 200 characters': 'Podaj nazwę leku, najwyżej 200 znaków',
	'Enter recorded instructions of up to 4000 characters': 'Podaj zalecenie, najwyżej 4000 znaków',
	'Event kind must be start, change or stop': 'Wybierz rodzaj zdarzenia',
	'Include effective_on or set it to null for an unknown date':
		'Podaj datę lub zaznacz, że jest nieznana',
	'Invalid document ID': 'Nieprawidłowy dokument',
	'Cycle start and request key are fixed': 'Początku planu nie można zmienić',
	'Edit or defer one revision at a time': 'Zapisz jedną zmianę naraz',
	'Use one completion method': 'Wybierz jeden sposób zakończenia',
	'Invalid cycle start': 'Nieprawidłowy początek planu',
	'Invalid evidence count': 'Nieprawidłowa liczba wyników',
	'Invalid request key': 'Odśwież stronę i spróbuj ponownie',
	'Source is too long': 'Źródło jest za długie',
	'No fields to update': 'Nie ma nic do zmiany',
	'Use non-empty requirements instead of test_keys': 'Dodaj co najmniej jeden wskaźnik',
	'Manual confirmation': 'Potwierdzone ręcznie',

	'Examination not found': 'Nie ma takiego badania',
	'Document not found': 'Nie ma takiego dokumentu',
	'Document file not found': 'Nie znaleziono pliku dokumentu',
	'Document unavailable': 'Dokument jest teraz niedostępny',
	'Document file unavailable': 'Plik dokumentu jest teraz niedostępny',
	'Test order not found': 'Nie ma takiego badania w planie',
	'Supplement not found': 'Nie ma takiego suplementu',
	'Weight entry not found': 'Nie ma takiego pomiaru',
	'Reading not found': 'Nie ma takiego pomiaru',
	'Experiment not found': 'Nie ma takiego eksperymentu',
	'Event not found': 'Nie ma takiego zdarzenia',
	'Token not found': 'Nie ma takiego klucza',
	'Result definition not found': 'Nie ma takiego wskaźnika',

	'Order changed. Refresh the plan before retrying.': 'Plan się zmienił. Odśwież stronę.',
	'Order already completed': 'To badanie jest już zakończone',
	'Request key already in use': 'Ten wpis jest już zapisany',
	'Send the current revision': 'Dane się zmieniły. Odśwież stronę.',
	'Current revision is required': 'Dane się zmieniły. Odśwież stronę.',
	'Revision conflict. Refresh history.': 'Dane się zmieniły. Odśwież historię.',
	'Event changed or unavailable. Reload before correcting it.':
		'Zdarzenie się zmieniło. Odśwież stronę przed poprawką.',
	'Schedule or review changed. Refresh before retrying.':
		'Plan lub ocena się zmieniły. Odśwież stronę.',
	'This experiment changed. Reload before saving.':
		'Eksperyment się zmienił. Odśwież stronę przed zapisem.',
	'Confirmed result unavailable': 'Potwierdzony wynik jest niedostępny',

	'Review requires a PDF up to 16 MiB': 'Odczyt działa dla plików PDF do 16 MB',
	'Source PDF unavailable or changed': 'Plik PDF jest niedostępny lub się zmienił',
	'Cannot read original PDF': 'Nie udało się odczytać pliku PDF',
	'Another page is processing. Try again.': 'Trwa odczyt innej strony. Spróbuj za chwilę.',
	'Page unavailable. Check the original PDF or enter results manually.':
		'Nie udało się odczytać strony. Sprawdź plik PDF lub wpisz wyniki ręcznie.',
	'A result from this PDF page is already in history. Remove duplicates and try again.':
		'Wynik z tej strony jest już zapisany. Usuń powtórzenia i spróbuj ponownie.',

	'Cannot access experiments': 'Nie udało się wczytać eksperymentów',
	'Cannot access room history': 'Nie udało się wczytać historii pokoju',
	'Cannot load history': 'Nie udało się wczytać historii',
	'Cannot load plan': 'Nie udało się wczytać planu',
	'Cannot load visit data': 'Nie udało się wczytać danych do wizyty',
	'Cannot save review': 'Nie udało się zapisać oceny',
	'Cannot read reminders': 'Nie udało się wczytać przypomnień',
	'Cannot disable reminders': 'Nie udało się wyłączyć przypomnień',
	'Cannot confirm private reminder settings': 'Nie udało się potwierdzić ustawień przypomnień',
	'Cannot update Health Auto Export': 'Nie udało się zmienić ustawień Health Auto Export',
	'Cannot start Withings connection': 'Nie udało się połączyć z Withings',
	'Cannot read Withings settings': 'Nie udało się wczytać ustawień Withings',
	'Cannot remove Withings': 'Nie udało się odłączyć Withings',
	'Connect Withings first': 'Najpierw połącz Withings',
	'Withings unavailable': 'Withings jest teraz niedostępny',
	'Withings sync failed': 'Synchronizacja z Withings się nie udała',
	'Withings rate limit': 'Withings prosi o przerwę. Spróbuj później.',
	'Withings authorization expired': 'Połączenie z Withings wygasło. Połącz ponownie.',
	'Retry Withings later': 'Spróbuj połączyć się z Withings później',
	'Connection unavailable or busy': 'Połączenie jest zajęte lub niedostępne',
	'Telegram unavailable': 'Telegram jest teraz niedostępny',
	'Journal unavailable': 'Dziennik jest teraz niedostępny',
	'Profile unavailable': 'Profil jest teraz niedostępny',
	'Export unavailable': 'Nie udało się przygotować kopii danych',
	'Source unavailable. Retry after six hours.':
		'Źródło jest niedostępne. Spróbuj ponownie za sześć godzin.',
	'Wait six hours between attempts for the same day and source.':
		'Ten sam dzień i źródło można odświeżyć raz na sześć godzin.',
	'Please wait before retrying': 'Odczekaj chwilę przed kolejną próbą',
	'Delete this source before changing its timezone':
		'Usuń to źródło, zanim zmienisz strefę czasową',
	'Daily total changed. Review and repair in Settings.':
		'Suma dzienna się zmieniła. Sprawdź ją w ustawieniach.',
	'Account removed. File cleanup pending.': 'Konto usunięte. Trwa usuwanie plików.',
	'Account could not be deleted': 'Nie udało się usunąć konta',

	'Latest confirmed result.': 'Najnowszy potwierdzony wynik.',
	'No confirmed result for this test.': 'Brak potwierdzonego wyniku tego badania.',
	'No confirmed results recorded.': 'Brak potwierdzonych wyników.',
	'No earlier result to compare.': 'Brak wcześniejszego wyniku do porównania.',
	'No treatment events recorded.': 'Brak zapisanych zdarzeń w leczeniu.',
	'A result is missing its value.': 'Jeden z wyników nie ma wartości.',
	'Ambiguous result. Check the recorded text and numeric value.':
		'Wynik jest niejednoznaczny. Sprawdź zapisany tekst i liczbę.',
	'Ambiguous results. Multiple records share a date. No single value selected.':
		'Kilka wyników ma tę samą datę, więc nie wybrano żadnego.',
	'Not comparable. Both results need exact numeric values in the same known unit.':
		'Tych wyników nie da się porównać. Oba muszą być liczbami w tej samej jednostce.',
	'The latest value was higher than the previous value.':
		'Najnowsza wartość jest wyższa od poprzedniej.',
	'The latest value was lower than the previous value.':
		'Najnowsza wartość jest niższa od poprzedniej.',
	'The two most recent values were equal.': 'Dwie ostatnie wartości są takie same.',
	'Only saved history questions are supported. I cannot diagnose, recommend treatment or doses, or make emergency decisions.':
		'Odpowiadam tylko na pytania o zapisaną historię. Nie stawiam diagnoz, nie zalecam leczenia ani dawek i nie oceniam nagłych przypadków.',

	'Stopped early.': 'Zakończono przed czasem.',
	'The four weeks are still in progress.': 'Cztery tygodnie jeszcze trwają.',
	'B met the improvement threshold.': 'Nowy nawyk osiągnął próg poprawy.',
	'B fell short of the improvement threshold.': 'Nowy nawyk nie osiągnął progu poprawy.',
	'A short, low-impact walk needs no equipment.': 'Krótki, lekki spacer nie wymaga sprzętu.',
	'Changes only the timing of your screen use.': 'Zmienia tylko porę korzystania z ekranu.',
	'A quiet routine you can do seated.': 'Spokojny nawyk, który można robić na siedząco.',
	'Time outdoors can be spent sitting down.': 'Czas na dworze można spędzić, siedząc.',
	'Keeps your evening routine the same and changes when it starts.':
		'Wieczorny rytuał zostaje ten sam, zmienia się tylko jego pora.',
	'A bedroom routine that needs no monitor.': 'Nawyk w sypialni, który nie wymaga czujnika.',
	'Uses the CO₂ monitor you listed to check your bedroom.':
		'Wykorzystuje Twój czujnik CO₂ w sypialni.',
	'Uses your bicycle for a short endurance activity.':
		'Wykorzystuje Twój rower do krótkiego wysiłku.',
	'A seated mobility routine needs no equipment.': 'Rozciąganie na siedząco nie wymaga sprzętu.',
	'Changes the timing of a usual dairy snack.': 'Zmienia porę zwykłej przekąski z nabiałem.',
	'Changes the timing of caffeine you already consume.': 'Zmienia porę kofeiny, którą już pijesz.',
	'Fits your preference to limit alcohol.': 'Pasuje do Twojego wyboru, aby ograniczać alkohol.',
	'Walking is hidden because you chose seated movement.':
		'Spacer jest ukryty, bo w profilu masz ruch na siedząco.',
	'Walking is outside your selected goals.': 'Spacer nie należy do Twoich celów.',
	'Cycling is hidden because you chose seated movement.':
		'Rower jest ukryty, bo w profilu masz ruch na siedząco.',
	'Cycling requires an endurance goal.': 'Rower wymaga celu „wytrzymałość”.',
	'Cycling requires a bicycle in your equipment list.': 'Rower wymaga roweru na liście sprzętu.',
	'Seated stretches require a mobility goal.': 'Rozciąganie wymaga celu „mobilność”.',
	'The CO₂ check requires a monitor in your equipment list.':
		'Sprawdzanie CO₂ wymaga czujnika na liście sprzętu.',
	'Dairy yogurt is outside your vegan diet.': 'Jogurt z mleka nie pasuje do diety wegańskiej.',
	'Yogurt is hidden because you excluded dairy.': 'Jogurt jest ukryty, bo wykluczasz nabiał.',
	'Drink timing is hidden because you excluded caffeine.':
		'Pora kawy jest ukryta, bo wykluczasz kofeinę.',
	'This routine requires an explicit preference to limit intake.':
		'Ten nawyk wymaga wyboru „ograniczam alkohol” w profilu.'
};

/** Comparison texts the server writes in Polish, for readers of English. */
const english: Record<string, string> = {
	'Jeden temat i energia': 'One topic and energy',
	'Pochłonięcie jednym tematem a pochłonięcie wieloma tematami':
		'Absorbed in one topic versus multiple topics',
	'Krótki sen i wysoka energia': 'Short sleep and high energy',
	'Sen krótszy o co najmniej godzinę od własnej średniej a sen co najmniej tak długi jak średnia':
		'Sleep at least an hour below your average versus at or above average',
	'Gonitwa myśli': 'Racing thoughts',
	'Gonitwa myśli a wyraźnie zaznaczony brak sygnałów':
		'Racing thoughts versus explicitly reporting no signals',
	'Trudność po rozpoczęciu': 'Difficulty after starting',
	'Trudność po rozpoczęciu a trudność przed rozpoczęciem tej samej czynności':
		'Difficulty after starting versus before starting the same activity',
	'Ziewanie i kofeina': 'Yawning and caffeine',
	'Znudzenie, senność i zapisana dawka kofeiny': 'Boredom, sleepiness and logged caffeine dose',
	'Poranna niechęć do działania': 'Low drive in the morning',
	'Mała chęć rozpoczęcia dnia (1–2) a duża (4–5)':
		'Low drive to start the day (1–2) versus high drive (4–5)',
	'Sprawdź wymagane wpisy i okna czasowe': 'Check the required entries and time windows',
	'Sen i energia': 'Sleep and energy',
	'Sen krótszy o ≥60 min od własnej średniej vs co najmniej średnia':
		'Sleep ≥60 min below your own average vs at or above it',
	Pochłonięcie: 'Absorption',
	'Potwierdzone pochłonięcie ≥90 vs <90 min': 'Confirmed absorption ≥90 vs <90 min',
	'Krótki sen i pochłonięcie': 'Short sleep and absorption',
	'Krótszy sen i ≥90 min pochłonięcia vs sen od średniej i <90 min':
		'Shorter sleep and ≥90 min of absorption vs average sleep and <90 min',
	Podróż: 'Travel',
	'Potwierdzona podróż vs pobyt w domu': 'Confirmed travel vs days at home',
	'Po powrocie': 'After a return',
	'Pierwszy dzień po powrocie vs dom poza tygodniem powrotu':
		'First day after a return vs home outside the return week',
	'Regularność treningów': 'Training regularity',
	'Tydzień z ≥3 dniami treningu vs 1 dzień': 'Week with ≥3 training days vs 1 day',
	'Zmienność energii': 'Energy variability',
	'Obciążenie społeczne': 'Social load',
	'Natężenie 4–5 vs 1–2': 'Intensity 4–5 vs 1–2',
	'Obciążenie sensoryczne': 'Sensory load',
	'Długość snu i wypoczęcie': 'Sleep length and rest',
	'Sen <7 h vs 7–9 h': 'Sleep <7 h vs 7–9 h',
	'Zmiana czasu i HRV': 'Clock changes and HRV',
	'Zmiana przesunięcia UTC vs stałe przesunięcie': 'UTC offset change vs steady offset',
	'Trening i nastrój': 'Training and mood',
	'Trening siłowy vs inny trening': 'Strength training vs other training',
	'Senność po posiłku': 'Sleepiness after a meal',
	'Dni z ≥5000 vs <5000 kroków, ocena do 2 h po posiłku':
		'Days with ≥5000 vs <5000 steps, rated within 2 h of a meal',
	'Skupienie i przeciążenie': 'Focus and overload',
	'Sesja skupienia ≥90 vs <90 min': 'Focus session ≥90 vs <90 min',
	'Rozpoczęcie i przyjemność': 'Getting started and pleasure',
	'Trudność 4–5 vs 1–2 przy podjętej próbie': 'Difficulty 4–5 vs 1–2 when attempted',
	Wolne: 'Days off',
	'Zaznaczone wolne vs dzień roboczy': 'Marked day off vs workday',
	'Typ dnia': 'Type of day',
	'Weekend vs dzień roboczy': 'Weekend vs weekday',
	'Pory roku': 'Seasons',
	'Czerwiec–sierpień vs grudzień–luty': 'June–August vs December–February',
	'Pory przejściowe': 'Spring and autumn',
	'Marzec–maj vs wrzesień–listopad': 'March–May vs September–November',
	'Prywatna ocena i sen': 'Private rating and sleep',
	'Prywatna ocena i nastrój': 'Private rating and mood',
	'Nastrój 4–5 vs 1–2': 'Mood 4–5 vs 1–2',
	'Prywatna ocena i ruch': 'Private rating and movement',
	'≥5000 vs <5000 kroków': '≥5000 vs <5000 steps',
	'Trend TSH i energia': 'TSH trend and energy',
	'Wzrost vs spadek między kolejnymi wynikami w tej samej jednostce':
		'Rise vs fall between consecutive results in the same unit',
	'Prywatna data i energia': 'Private date and energy',
	'28 dni po vs 28 dni przed wybraną datą': '28 days after vs 28 days before the chosen date',
	'Regularność czytania': 'Reading regularity',
	'≥4 vs <4 dni z odnotowanym czytaniem w 7 dniach':
		'≥4 vs <4 days with recorded reading in 7 days',
	'Energia z zapisanych posiłków': 'Energy in logged meals',
	'≥1500 vs <1500 zapisanych kcal': '≥1500 vs <1500 logged kcal',
	'Ciśnienie skurczowe z pomiarów': 'Measured systolic pressure',
	'Średnia dzienna ≥120 vs <120 mmHg': 'Daily mean ≥120 vs <120 mmHg',
	'Tętno z pomiarów': 'Measured pulse',
	'Średnia dzienna ≥70 vs <70 uderzeń/min': 'Daily mean ≥70 vs <70 beats/min',
	'Zaobserwowane odtworzenia': 'Observed playbacks',
	'≥2 vs <2 zaobserwowane odtworzenia': '≥2 vs <2 observed playbacks',
	'Praca i energia': 'Work and energy',
	'Pomiar aktywności przez 3 dni, ≥18 vs <18 godz. łącznie':
		'Measured activity over 3 days, ≥18 vs <18 h in total',
	'Praca i zainteresowanie': 'Work and interest',
	'Praca i krótki sen': 'Work and short sleep',
	'≥18 godz. pracy w 3 dni i sen ≥60 min poniżej własnej średniej vs <18 godz. i sen od średniej':
		'≥18 h of work in 3 days and sleep ≥60 min below your average vs <18 h and average sleep',
	'Zmiany aplikacji': 'App switches',
	'≥30 vs <30 zarejestrowanych zmian aplikacji': '≥30 vs <30 recorded app switches',
	'Przerwy w aktywności': 'Breaks in activity',
	'≥3 vs <3 zarejestrowane przerwy': '≥3 vs <3 recorded breaks',
	'Zajętość w kalendarzu': 'Busy calendar',
	'≥4 vs <4 godz. zajętego czasu': '≥4 vs <4 busy hours',
	'Wolne w kalendarzu': 'Leave in the calendar',
	'Oznaczone wolne vs oznaczony dzień roboczy': 'Marked leave vs marked workday',
	Czytanie: 'Reading',
	'≥30 vs <30 min czytania': '≥30 vs <30 min of reading',
	Muzyka: 'Music',
	'≥30 vs <30 min słuchania': '≥30 vs <30 min of listening',
	'Oglądanie filmów': 'Watching films',
	'≥60 vs <60 min oglądania, bez liczenia filmów': '≥60 vs <60 min watched, without counting films',
	'Fotografia · pomiar': 'Photography · measured',
	'≥30 vs <30 min zarejestrowanej aktywności': '≥30 vs <30 min of recorded activity',
	'Fotografia · oszacowanie': 'Photography · estimated',
	'≥30 vs <30 min szacowanej aktywności': '≥30 vs <30 min of estimated activity',
	'Temperatura w domu podczas snu': 'Home temperature during sleep',
	'Średnia w czasie snu ≥21 vs <21 °C': 'Average during sleep ≥21 vs <21 °C',
	'Wilgotność w domu podczas snu': 'Home humidity during sleep',
	'Średnia w czasie snu ≥50 vs <50%': 'Average during sleep ≥50 vs <50%',
	'Światło w domu podczas snu': 'Home light during sleep',
	'Średnia w czasie snu ≥10 vs <10 lx': 'Average during sleep ≥10 vs <10 lx',
	'Temperatura na zewnątrz': 'Outdoor temperature',
	'Średnia dobowa ≥20 vs <20 °C': 'Daily average ≥20 vs <20 °C',
	'Powietrze na zewnątrz': 'Outdoor air',
	'Średnie dobowe PM2,5 ≥15 vs <15 μg/m³': 'Daily average PM2.5 ≥15 vs <15 μg/m³',

	'Włącz dziennik w ustawieniach zgód': 'Turn the journal on in consents',
	'Wybierz osobno i potwierdź dostęp dla tego raportu':
		'Choose it on its own and confirm access for this report',
	'Wybierz osobno i potwierdź dostęp dla tego raportu przy aktywnej zgodzie na dane wrażliwe':
		'Choose it on its own and confirm access, with the sensitive ratings consent on',
	'Potrzebne są co najmniej 7 nocy odniesienia i kolejny pomiar snu':
		'Needs at least 7 earlier nights and another sleep reading',
	'Zapisz początek i koniec okresu pochłonięcia': 'Record when the absorption started and ended',
	'Oznacz pobyt w domu i potwierdzoną podróż z datą powrotu':
		'Mark days at home and a confirmed trip with its return date',
	'Potrzebne są zapisane treningi z pełnych tygodni': 'Needs recorded training from full weeks',
	'Oceń natężenie obciążenia społecznego': 'Rate how strong the social load was',
	'Oceń natężenie obciążenia sensorycznego': 'Rate how strong the sensory load was',
	'Potrzebny jest pomiar długości snu': 'Needs a sleep duration reading',
	'Potrzebne są datowane przesunięcia czasu UTC i HRV o tej samej definicji':
		'Needs dated UTC offsets and HRV of one definition',
	'Potrzebne są treningi ze znanym rodzajem': 'Needs training with a known type',
	'Zapisz posiłek i rutynową senność do 2 godzin później, potrzebny jest też pomiar kroków':
		'Record a meal and your sleepiness within 2 hours. Steps are needed as well',
	'Zapisz początek i koniec sesji skupienia': 'Record when the focus session started and ended',
	'Oceń trudność rozpoczęcia i przyjemność przy tej samej próbie':
		'Rate the difficulty of starting and the pleasure of the same attempt',
	'Oznacz dni wolne w historii': 'Mark days off in the history',
	'Sprawdź zakres dat i typy dni': 'Check the dates and types of days',
	'Oceń nastrój przy rutynowym wpisie': 'Rate your mood in a routine entry',
	'Potrzebne są dzienne pomiary kroków': 'Needs daily step counts',
	'Potrzebne są kolejne potwierdzone wyniki w tej samej jednostce':
		'Needs consecutive confirmed results in the same unit',
	'Sprawdź dostępność obserwacji w obu grupach': 'Check that both groups have observations',
	'Brak obserwacji w pierwszej grupie': 'No observations in the first group',
	'Brak obserwacji w grupie odniesienia': 'No observations in the reference group',
	'Wynik w co najmniej połowie okien każdej grupy':
		'An outcome in at least half of the windows in each group',
	'Co najmniej 4 niezależne pary z wynikiem z podobnej pory i typu dnia':
		'At least 4 independent pairs from a similar time and type of day',
	'Uzupełnij wynik w porównywalnych oknach': 'Add the outcome in comparable windows',
	'Wybierz dłuższy okres z porównywalnymi dniami': 'Choose a longer period with comparable days',
	'Wybierz okno obejmujące co najmniej dwa dni': 'Choose a window of at least two days',
	'Kontynuuj w porównywalnych porach': 'Keep going at comparable times',
	'Wybierz zapisaną datę z okresu raportu': 'Choose a recorded date within the report',
	'Jedno zdarzenie · tylko opis, za mało danych do oszacowania niepewności':
		'One event · description only, too little data to estimate uncertainty'
};

const reload = ' Reload to see available routines.';
const fileTypes = 'Unsupported document type. Allowed types: ';

/** Puts a message from the server into the reader's language, or returns it unchanged. */
export function serverText(text: string): string {
	if (locale() === 'en') return english[text] ?? text;
	if (text.endsWith(reload)) {
		return `${serverText(text.slice(0, -reload.length))} Odśwież stronę, aby zobaczyć dostępne nawyki.`;
	}
	if (text.startsWith(fileTypes)) return 'Dodaj plik PDF lub zdjęcie: JPEG, PNG albo WebP';
	return polish[text] ?? text;
}
