#ifndef MyAppVersion
  #define MyAppVersion "1.3.4"
#endif

[Setup]
AppId={{8F4B9E2A-6C3D-4A1E-9B7F-2D5C8A1E3F90}
AppName=Wingvox
AppVersion={#MyAppVersion}
AppVerName=Wingvox {#MyAppVersion}
AppPublisher=Wingvox (Hobby-Projekt, inoffiziell)
AppPublisherURL=https://github.com/elron1708/wingvox
DefaultDirName={localappdata}\Programs\Wingvox
DefaultGroupName=Wingvox
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
DirExistsWarning=no
OutputDir=..\..\dist
OutputBaseFilename=Wingvox-Setup
SetupIconFile=..\..\icon.ico
UninstallDisplayIcon={app}\Wingvox.exe
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern

[Languages]
Name: "german"; MessagesFile: "compiler:Languages\German.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
german.DiskNotice=Hinweis zum Speicherplatz: Für den Lokal-Modus (Ollama + KI-Modell) werden ca. 3–6 GB freier Speicherplatz benötigt. Bei Nutzung über Cloud-Anbieter (z. B. NVIDIA NIM, OpenRouter) reichen unter 50 MB.
english.DiskNotice=Disk space note: Local mode (Ollama + AI model) requires approx. 3–6 GB of free disk space. Cloud-only usage (e.g. NVIDIA NIM, OpenRouter) requires less than 50 MB.
german.DesktopShortcut=Desktop-Verknüpfung erstellen (empfohlen)
english.DesktopShortcut=Create a desktop shortcut (recommended)

[Messages]
german.WelcomeLabel2=Dieser Assistent installiert [name/ver] auf deinem Computer.%n%nHinweis zum Speicherplatz: Für den Lokal-Modus (Ollama + KI-Modell) werden ca. 3–6 GB freier Speicherplatz benötigt. Bei Cloud-Nutzung reichen unter 50 MB.%n%nIm nächsten Schritt kannst du den Installationsordner (z. B. auch auf Laufwerk D:) frei wählen.
english.WelcomeLabel2=This will install [name/ver] on your computer.%n%nDisk space note: Local mode (Ollama + AI model) requires approx. 3–6 GB of free disk space. Cloud-only usage requires less than 50 MB.%n%nIn the next step you can freely choose the installation folder (e.g. on drive D:).
german.SelectDirDesc=Wo soll Wingvox installiert werden? (Empfehlung für Lokal-KI: Laufwerk mit mindestens 3–6 GB freiem Speicher wählen)
english.SelectDirDesc=Where should Wingvox be installed? (Recommendation for local AI: choose a drive with at least 3–6 GB free space)

[Tasks]
Name: "desktopicon"; Description: "{cm:DesktopShortcut}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
Source: "..\..\dist\Wingvox.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\internal\webui\seite\LIZENZEN.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\internal\webui\seite\DATENSCHUTZ.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\internal\webui\seite\DATENSCHUTZ-EN.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\Wingvox"; Filename: "{app}\Wingvox.exe"
Name: "{group}\Wingvox deinstallieren"; Filename: "{uninstallexe}"
Name: "{autodesktop}\Wingvox"; Filename: "{app}\Wingvox.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\Wingvox.exe"; Description: "{cm:LaunchProgram,Wingvox}"; Flags: nowait postinstall skipifsilent
