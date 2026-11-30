package ubus

// SIDLength — длина SID rpcd (RPC_SID_LEN, rpcd session.c). Значение совпадает
// с UH_UBUS_DEFAULT_SID uhttpd.
const SIDLength = 32

// ValidSID проверяет формат SID по решению D3/#66 §6.4: ровно 32 символа
// [0-9a-f]. Регистр и любые другие символы отвергаются: rpcd генерирует
// строку из 32 шестнадцатеричных цифр нижнего регистра, а «похожий» SID не
// должен доходить до вызова session.access.
func ValidSID(sid string) bool {
	if len(sid) != SIDLength {
		return false
	}
	for i := 0; i < len(sid); i++ {
		c := sid[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// RedactSID возвращает безопасное представление SID для журнала: префикс
// «sid:» и первые 8 символов. Полный SID не возвращается никогда, в том числе
// для некорректного значения.
func RedactSID(sid string) string {
	switch {
	case sid == "":
		return "sid:<none>"
	case ValidSID(sid):
		return "sid:" + sid[:8]
	default:
		return "sid:<invalid>"
	}
}
