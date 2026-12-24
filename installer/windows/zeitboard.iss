; ZeitBoard-Setup.exe: the one file people download for Windows (ADR-0093). It
; installs, updates, repairs and removes ZeitBoard for the account that runs it.
; For a computer that only serves it carries server.iss, which needs an
; administrator, and hands over to it.
;
; Quietly, for a script:  ZeitBoard-Setup.exe /VERYSILENT [/RUNS=both|app|server]
;                         [/TASKS=desktop]
#include "look.iss"

[Setup]
AppId={#AppGuid}
AppName=ZeitBoard
AppVerName=ZeitBoard {#Version}
VersionInfoDescription=Installs ZeitBoard {#Version}
DefaultDirName={localappdata}\Programs\ZeitBoard
PrivilegesRequired=lowest
Uninstallable=ForThisAccount
UninstallDisplayName=ZeitBoard
UninstallDisplayIcon={app}\ZeitBoard.exe
OutputDir=..\..\dist
OutputBaseFilename=ZeitBoard-Setup
SetupMutex=ZeitBoardSetup

[Messages]
SetupAppTitle=Install ZeitBoard
SetupWindowTitle=Install ZeitBoard
UninstallAppTitle=Remove ZeitBoard
UninstallAppFullTitle=Remove ZeitBoard
ExitSetupTitle=Install ZeitBoard
ExitSetupMessage=ZeitBoard is not installed yet.%n%nStop installing it?

[Tasks]
Name: "desktop"; Description: "Put a shortcut on the desktop"; Flags: unchecked

[Files]
Source: "..\..\apps\desktop\build\bin\ZeitBoard.exe"; DestDir: "{app}"; Flags: ignoreversion; Check: ForThisAccount
Source: "..\..\apps\desktop\build\bin\zeitboard-local-mcp.exe"; DestDir: "{app}"; Flags: ignoreversion; Check: ForThisAccount
Source: "..\..\LICENSE"; DestDir: "{app}"; DestName: "Licence.txt"; Flags: ignoreversion; Check: ForThisAccount
Source: "..\..\dist\Third-party notices.txt"; DestDir: "{app}"; Flags: ignoreversion; Check: ForThisAccount
Source: "out\ZeitBoard-Server-Setup.exe"; Flags: dontcopy nocompression

[Icons]
Name: "{autoprograms}\ZeitBoard"; Filename: "{app}\ZeitBoard.exe"; Check: ForThisAccount
Name: "{autodesktop}\ZeitBoard"; Filename: "{app}\ZeitBoard.exe"; Tasks: desktop; Check: ForThisAccount

[UninstallDelete]
Type: files; Name: "{app}\installed.json"

[Code]
const
  { Windows' web view, which ZeitBoard's window is drawn with, by the number
    Microsoft gives it. Windows 11 has it, and nearly every Windows 10. }
  WebViewKey = 'Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WebViewSetup = 'https://go.microsoft.com/fwlink/p/?LinkId=2124703';

var
  First: TWizardPage;
  Both, OnlyApp, OnlyServer: TNewRadioButton;
  Shortcut: TNewCheckBox;
  Installing: TNewStaticText;
  Runs, Doing, AppVersion, ServerVersion: String;
  AppHere, ServerHere: Integer;
  WasOpen: Boolean;

function ForThisAccount: Boolean;
begin
  Result := Runs <> 'server';
end;

function InitializeSetup: Boolean;
begin
  AppHere := Here(HKCU, AppKey, AppVersion);
  ServerHere := Here(HKLM, ServerKey, ServerVersion);
  Runs := LowerCase(ExpandConstant('{param:runs|both}'));
  if (Runs <> 'app') and (Runs <> 'server') then
    Runs := 'both';
  Result := True;
  if WizardSilent and ((ForThisAccount and (AppHere = Later)) or (not ForThisAccount and (ServerHere = Later))) then begin
    Log('This computer has a newer one.');
    Result := False;
  end;
end;

function PutChoice(const Name, Meaning: String; Top: Integer): TNewRadioButton;
begin
  Result := TNewRadioButton.Create(First);
  Result.Parent := First.Surface;
  Result.Font.Size := 10;
  Result.Caption := Name;
  Result.SetBounds(Px(Edge), Px(Top), Px(532), Px(22));
  PutQuiet(First.Surface, Meaning, Edge + Beside, Top + 23, 512);
end;

{ What runs on this computer, asked the first time. }
procedure AskWhatRuns;
begin
  PutHeading(First.Surface, 'Install ZeitBoard for your account', Edge, 0, 532);
  PutWords(First.Surface, 'On this computer', Edge, 48, 532).Font.Style := [fsBold];
  Both := PutChoice('ZeitBoard, with its server', 'The usual choice. This computer keeps your phone and other computers in step.', 76);
  if ServerHere = Nothing then begin
    OnlyApp := PutChoice('Only the app', 'The server is on another computer. Have its code ready.', 126);
    OnlyServer := PutChoice('Only the server', 'For a computer that is always on. It has no window and needs an administrator.', 176);
  end else begin
    OnlyApp := PutChoice('Only the app', 'For the server that is here. The Start menu shows its code.', 126);
    OnlyServer := PutChoice('Only the server', 'It is here already. This installs it again, and shows a new code.', 176);
    Both.Enabled := False; { That would be a second one. }
    if Runs = 'both' then
      Runs := 'app';
  end;
  Both.Checked := Runs = 'both';
  OnlyApp.Checked := Runs = 'app';
  OnlyServer.Checked := Runs = 'server';
  Shortcut := TNewCheckBox.Create(First);
  Shortcut.Parent := First.Surface;
  Shortcut.Font.Size := 10;
  Shortcut.Caption := 'Put a shortcut on the desktop';
  Shortcut.SetBounds(Px(Edge), Px(236), Px(532), Px(22));
  Shortcut.Checked := WizardIsTaskSelected('desktop');
end;

procedure Say(const Heading, Words, Button: String);
begin
  PutHeading(First.Surface, Heading, Edge, 0, 532);
  PutWords(First.Surface, Words, Edge, 46, 532);
  Doing := Button;
end;

procedure InitializeWizard;
var
  Words: String;
begin
  DressWizard;
  First := CreateCustomPage(wpWelcome, '', '');
  if AppHere = Older then begin
    Words := 'This computer has ' + AppVersion + '. ZeitBoard closes, updates and opens again. Everything you have recorded stays.';
    if ServerHere = Older then
      Words := Words + ' The server here is updated after it, which needs an administrator.';
    Say('Update ZeitBoard to {#Version}', Words, 'Update');
  end else if AppHere = Later then
    Say('This computer has a newer ZeitBoard', 'It has ' + AppVersion + '. This file is {#Version}.', '')
  else if ServerHere = Older then begin
    Runs := 'server';
    Say('Update the server to {#Version}', 'This computer has ' + ServerVersion + '. The server stops for a moment. Everything it keeps stays. Windows asks for an administrator.', 'Update');
  end else if AppHere = Same then
    Say('ZeitBoard {#Version} is already here', 'Install it again if something is wrong with it. Everything you have recorded stays.', 'Install again')
  else begin
    Doing := 'Install';
    AskWhatRuns;
  end;
  if Doing = 'Update' then begin
    WizardForm.Caption := 'Update ZeitBoard';
    Installing := PutWorking('Updating ZeitBoard', 'It opens by itself when this is done.');
  end else
    Installing := PutWorking('Installing ZeitBoard', 'It opens by itself when this is done.');
  PutFoot(WizardForm, 'Version {#Version}');
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := PageID = wpSelectTasks;
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  WizardForm.BackButton.Visible := False;
  if CurPageID = First.ID then begin
    WizardForm.NextButton.Caption := Doing;
    WizardForm.NextButton.Visible := Doing <> '';
    if Doing = '' then
      WizardForm.CancelButton.Caption := 'Close'
    else
      WizardForm.ActiveControl := WizardForm.NextButton;
  end;
end;

procedure CancelButtonClick(CurPageID: Integer; var Cancel, Confirm: Boolean);
begin
  Confirm := CurPageID = wpInstalling; { Until then nothing was done. }
end;

{ The server's own setup asks Windows for an administrator, and goes on from
  there. This one waits, for the file is in its folder. }
function SetUpServer(const Options: String): Boolean;
var
  Code: Integer;
begin
  ExtractTemporaryFile('ZeitBoard-Server-Setup.exe');
  if not WizardSilent then
    WizardForm.Hide;
  Result := ShellExec('runas', ExpandConstant('{tmp}\ZeitBoard-Server-Setup.exe'), Options, '', SW_SHOWNORMAL, ewWaitUntilTerminated, Code) and (Code = 0);
  if not Result then
    Log('The server was not set up: ' + SysErrorMessage(Code));
  if WizardSilent then
    exit;
  { This window has to be there for setup to go on. With the server set up,
    nothing is left to see in it. }
  if Result then
    WizardForm.Left := -32000;
  WizardForm.Show;
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if CurPageID <> First.ID then
    exit;
  if (Both <> nil) and not WizardSilent then begin
    if OnlyServer.Checked then
      Runs := 'server'
    else if OnlyApp.Checked then
      Runs := 'app'
    else
      Runs := 'both';
    if Shortcut.Checked then
      WizardSelectTasks('desktop')
    else
      WizardSelectTasks('!desktop');
  end;
  if not ForThisAccount then begin
    { What is left of this setup then installs nothing. }
    WizardForm.DirEdit.Text := ExpandConstant('{tmp}\nothing');
    if WizardSilent then
      Result := SetUpServer('/VERYSILENT /SUPPRESSMSGBOXES')
    else
      Result := SetUpServer('');
  end;
end;

{ ZeitBoard is asked to end, as someone would end it. }
function CloseZeitBoard: String;
var
  App: String;
  Code: Integer;
begin
  App := ExpandConstant('{app}\ZeitBoard.exe');
  Result := '';
  if not InUse(App) then
    exit;
  WasOpen := True;
  repeat
    Exec(App, '--quit', '', SW_HIDE, ewWaitUntilTerminated, Code);
    if WaitUntilEnded(App, 20) then
      exit;
  until SuppressibleMsgBox('ZeitBoard is still running. End it with the icon beside the clock, then try again.', mbError, MB_RETRYCANCEL, IDCANCEL) <> IDRETRY;
  Result := 'ZeitBoard is still running. Nothing was changed.';
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Helper: String;
  Code: Integer;
begin
  Result := '';
  if not ForThisAccount then
    exit;
  { Whether it starts here is known before the one it replaces is let go. }
  ExtractTemporaryFile('ZeitBoard.exe');
  if not Exec(ExpandConstant('{tmp}\ZeitBoard.exe'), '--check', '', SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) then
    Result := 'This ZeitBoard does not start on this computer. Nothing was changed.'
  else
    Result := CloseZeitBoard;
  { Another program may be using the part for assistants. It keeps the one it
    has, under another name, until it ends. }
  Helper := ExpandConstant('{app}\zeitboard-local-mcp');
  DeleteFile(Helper + '.old');
  if (Result = '') and InUse(Helper + '.exe') then
    RenameFile(Helper + '.exe', Helper + '.old');
  Result := Stop('ZeitBoard was not installed', Result);
end;

function HasWebView: Boolean;
var
  Version: String;
begin
  Result := (RegQueryStringValue(HKLM32, 'Software\' + WebViewKey, 'pv', Version) or RegQueryStringValue(HKCU, 'Software\' + WebViewKey, 'pv', Version))
    and (Version <> '') and (Version <> '0.0.0.0');
end;

procedure FetchWebView;
var
  Code: Integer;
begin
  SayWords(Installing, 'Windows is missing WebView2, which draws ZeitBoard''s window. It is being fetched from Microsoft, which can take a few minutes.');
  if Rail <> nil then
    Rail.Visible := False; { It does not say how long it takes. }
  WizardForm.ProgressGauge.Style := npbstMarquee;
  try
    DownloadTemporaryFile(WebViewSetup, 'WebView2.exe', '', nil);
    if not Exec(ExpandConstant('{tmp}\WebView2.exe'), '/silent /install', '', SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) then
      Log(Format('Microsoft''s setup of WebView2 ended with %d.', [Code]));
  except
    Log(GetExceptionMessage);
  end;
  WizardForm.ProgressGauge.Style := npbstNormal;
  if not HasWebView then
    SuppressibleMsgBox('ZeitBoard is installed, but Windows is missing WebView2, which draws its window, and it could not be fetched from Microsoft. Connect to the internet, then open this file again.', mbError, MB_OK, IDOK);
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  Code: Integer;
begin
  if not ForThisAccount then
    exit;
  if CurStep = ssPostInstall then begin
    if not FileExists(ExpandConstant('{app}\installed.json')) then
      SaveStringToFile(ExpandConstant('{app}\installed.json'), '{"runs":"' + Runs + '"}' + #13#10, False);
    if not HasWebView then
      FetchWebView;
  end;
  if CurStep = ssDone then begin
    if not WizardSilent and (AppHere = Older) and (ServerHere = Older) then
      SetUpServer('/SILENT');
    if WasOpen or not WizardSilent then
      Exec(ExpandConstant('{app}\ZeitBoard.exe'), '', ExpandConstant('{app}'), SW_SHOWNORMAL, ewNoWait, Code);
  end;
end;

{ ---- removing }

function InitializeUninstall: Boolean;
var
  Records: Boolean;
begin
  Result := UninstallSilent;
  if Result then
    exit;
  Keeping := 'What you have recorded stays on this computer, and is there again if you install ZeitBoard later.';
  Deleting := 'Everything you have recorded on this computer goes with it.';
  if AskToRemove('Remove ZeitBoard', 'Delete everything I have recorded as well', 'This cannot be undone. Your phone keeps what it has.', Records) then
    RemoveNow(Records);
end;

procedure InitializeUninstallProgressForm;
begin
  DressRemoving('Removing ZeitBoard', 'This takes a moment.');
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  App, Options: String;
  Code: Integer;
begin
  if CurUninstallStep <> usUninstall then
    exit;
  App := ExpandConstant('{app}\ZeitBoard.exe');
  if not FileExists(App) then
    exit;
  if InUse(App) then begin
    Exec(App, '--quit', '', SW_HIDE, ewWaitUntilTerminated, Code);
    WaitUntilEnded(App, 20);
  end;
  Options := '--forget';
  if RecordsGo then
    Options := Options + ' --delete-records';
  if not Exec(App, Options, '', SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) then
    if RecordsGo and DirExists(ExpandConstant('{userappdata}\ZeitBoard')) then
      SuppressibleMsgBox('Not everything you have recorded could be deleted. What is left is in ' + ExpandConstant('{userappdata}\ZeitBoard') + '.', mbError, MB_OK, IDOK);
  DeleteFile(ExpandConstant('{app}\zeitboard-local-mcp.old'));
end;
