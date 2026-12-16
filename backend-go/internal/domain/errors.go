package domain

import "errors"

var (
	ErrBadRequest          = errors.New("некорректный запрос")
	ErrValidation          = errors.New("ошибка валидации входных данных")
	ErrInvalidFileFormat   = errors.New("поддерживаются только файлы .docx")
	ErrInvalidDocx         = errors.New("повреждённый или некорректный файл .docx")
	ErrPayloadTooLarge     = errors.New("превышен допустимый размер файла")
	ErrUnauthorized        = errors.New("требуется авторизация")
	ErrInvalidCredentials  = errors.New("неверный логин или пароль")
	ErrRefreshTokenInvalid = errors.New("сессия недействительна, выполните вход повторно")
	ErrForbidden           = errors.New("доступ запрещён")
	ErrDeadlinePassed      = errors.New("срок сдачи работы истёк")
	ErrNotFound            = errors.New("ресурс не найден")
	ErrVersionConflict     = errors.New("работа была обновлена, обновите страницу")
	ErrInternal            = errors.New("внутренняя ошибка сервера")
	ErrServiceUnavailable  = errors.New("сервис временно недоступен")
	ErrRateLimited         = errors.New("слишком много запросов, повторите позже")
)
