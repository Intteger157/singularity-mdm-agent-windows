<p align="center">
  <img src="logo.svg" width="88" height="88" alt="">
</p>
<h1 align="center">Singularity MDM · Windows Agent</h1>
<p align="center"><strong>Служба Windows и приложение в системном трее для Singularity MDM</strong></p>
<p align="center">
  <a href="#build">Сборка EXE</a> ·
  <a href="#release">Пакеты MSI</a> ·
  <a href="docs/service.md">Диагностика</a> ·
  <a href="https://github.com/Intteger157/singularity-mdm">Сервер и консоль</a>
</p>

Агент передаёт серверу сведения об устройстве, применяет политики, устанавливает приложения и возвращает результаты команд. Исходники службы, иконки и установщика находятся в этом репозитории. Для сборки EXE достаточно Windows, PowerShell и Go.

<a id="build"></a>
## Собрать EXE

Откройте PowerShell на **Windows x64** с **Go 1.25+**. Первый запуск скачает зависимости Go и утилиту `rsrc` для иконки.

```powershell
git clone https://github.com/Intteger157/singularity-mdm-agent-windows.git
cd singularity-mdm-agent-windows
.\build-agent.ps1
```

Готовый файл — **`installer\staging\singularity-agent.exe`**. Для этой сборки не нужны сервер, токен или WiX. Если скачали ZIP через **Code → Download ZIP**, распакуйте архив и выполните последнюю команду в папке со скриптом.

<a id="release"></a>
## Выбрать пакет

| Задача | Файл полного выпуска | Как использовать |
|---|---|---|
| Автоматическая регистрация | `singularity-agent-<версия>.exe` | Загрузите в раздел Autopilot консоли |
| Новый компьютер | `singularity-agent-<версия>-enrollment.msi` | Передайте установщик через закрытый канал |
| Обновление | `singularity-agent-<версия>-update.msi` | Установите поверх агента на уже зарегистрированном ПК |

### Только обновление

Для MSI установите WiX с поддержкой схемы v4. Сборка проверена на WiX 6.0.1. Укажите адрес сервера, на котором компьютер уже зарегистрирован.

```powershell
.\build-agent.ps1 -UpdateOnly -ServerUrl "https://mdm.example.com"
```

Результат — `installer\dist\singularity-agent-update.msi`. Установщик использует сохранённые учётные данные устройства.

### Полный выпуск

В консоли выберите **Устройства → Windows → Добавить устройство**. Подставьте адрес своей установки и введите токен организации в скрытом приглашении PowerShell.

```powershell
.\build-agent.ps1 -Release -ServerUrl "https://mdm.example.com"
```

Скрипт один раз компилирует EXE и упаковывает его в оба MSI. Все три файла появятся в `installer\dist\<версия>\`.

> [!WARNING]
> Из MSI регистрации можно извлечь токен организации. Храните этот пакет в закрытом хранилище. Исключите его из публичных релизов, логов и артефактов CI.

## Проверить установку

```powershell
Get-Service SingularityMDMAgent
```

Ожидаемый статус — `Running`. В карточке компьютера проверьте версию агента и время последнего подключения. Если служба запущена, но данные не обновляются, откройте [инструкцию по диагностике](docs/service.md).

## Разработка

- Запустите `go test ./...` в Windows.
- Перед выпуском увеличьте `AgentVersion` в [identity.go](internal/brand/identity.go). Версия используется в имени EXE и обоих MSI.
- Скрипт пишет файлы внутри клона. Для дополнительного локального копирования EXE укажите `-AutopilotDir`. [Подробнее о выпуске и обновлениях](installer/README.md).

[Singularity MDM](https://github.com/Intteger157/singularity-mdm) · [Apache License 2.0](LICENSE) · [NOTICE](NOTICE)
