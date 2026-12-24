; ZeitBoard-Server-Setup.exe: sets ZeitBoard's server up on a computer that only
; serves, for everyone, and shows the code that connects a phone or another
; computer (ADR-0093). It is not downloaded by itself: ZeitBoard-Setup.exe carries
; it, asks what is to be asked, and starts it with an administrator's rights.
#include "look.iss"

[Setup]
AppId={#ServerGuid}
AppName=ZeitBoard's server
AppVerName=ZeitBoard's server {#Version}
VersionInfoDescription=Installs ZeitBoard's server {#Version}
DefaultDirName={commonpf64}\ZeitBoard Server
PrivilegesRequired=admin
UninstallDisplayName=ZeitBoard's server
UninstallDisplayIcon={app}\zeitboardd.exe
OutputDir=out
OutputBaseFilename=ZeitBoard-Server-Setup
SetupMutex=Global\ZeitBoardServerSetup

[Messages]
SetupAppTitle=Install ZeitBoard
SetupWindowTitle=Install ZeitBoard
UninstallAppTitle=Remove ZeitBoard's server
UninstallAppFullTitle=Remove ZeitBoard's server
ExitSetupTitle=Install ZeitBoard
ExitSetupMessage=The server is not installed yet.%n%nStop installing it?

[Files]
Source: "..\..\apps\server\bin\zeitboardd.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; DestName: "Licence.txt"; Flags: ignoreversion
Source: "..\..\dist\Third-party notices.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{commonprograms}\ZeitBoard's server"; Filename: "{app}\zeitboardd.exe"; Parameters: "pair"; Comment: "Shows a code that connects a phone or another computer"

[Code]
const
  Click = $00F5;

var
  Ready: TWizardPage;
  Code, Came, Where: TNewStaticText;
  Picture: TBitmapImage;
  Timer: Longword;
  Problem, Shown, Folder, Before: String;
  Updating: Boolean;

function SetTimer(Window, ID, Milliseconds, Callback: Longword): Longword;
  external 'SetTimer@user32.dll stdcall';
function KillTimer(Window, ID: Longword): Boolean;
  external 'KillTimer@user32.dll stdcall';

function Server: String;
begin
  Result := ExpandConstant('{app}\zeitboardd.exe');
end;

function InitializeSetup: Boolean;
begin
  Updating := Here(HKLM, ServerKey, Before) = Older;
  Result := True;
end;

procedure InitializeWizard;
var
  Side: Integer;
begin
  DressWizard;
  Ready := CreateCustomPage(wpInstalling, '', '');
  Where := PutFoot(WizardForm, 'Version {#Version}');
  if Updating then begin
    WizardForm.Caption := 'Update ZeitBoard';
    PutWorking('Updating the server', 'Your devices connect to it again by themselves.');
    PutHeading(Ready.Surface, 'The server is updated', Edge, 0, 532);
    PutWords(Ready.Surface, 'It runs, and your devices connect to it again by themselves.', Edge, 46, 532);
    exit;
  end;
  PutWorking('Installing the server', 'Then this shows the code that connects your phone and your other computer.');
  Side := 176;
  Picture := TBitmapImage.Create(Ready);
  Picture.Parent := Ready.Surface;
  Picture.Stretch := True;
  Picture.SetBounds(Px(Edge), 0, Px(Side), Px(Side));
  PutHeading(Ready.Surface, 'The server is running', Edge + Side + 24, 0, 340);
  PutWords(Ready.Surface, 'On your other computer, install ZeitBoard, choose Only the app and type this code.', Edge + Side + 24, 42, 340);
  Code := PutText(Ready.Surface, 'Consolas', 15, ' ', Edge + Side + 24, 92, 340);
  PutQuiet(Ready.Surface, 'Your phone can scan the QR Code. The code renews itself, and the Start menu shows a new one any time.', Edge + Side + 24, 128, 340);
  Came := PutWords(Ready.Surface, ' ', Edge, Side + 20, 532);
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  WizardForm.BackButton.Visible := False;
  if (CurPageID = wpReady) and not WizardSilent then
    { Everything was asked already. A quiet setup goes on by itself. }
    PostMessage(WizardForm.NextButton.Handle, Click, 0, 0)
  else if CurPageID = Ready.ID then begin
    WizardForm.NextButton.Caption := 'Close';
    WizardForm.NextButton.Left := WizardForm.CancelButton.Left;
    WizardForm.CancelButton.Visible := False;
  end;
end;

{ Shows what zeitboardd keeps in the folder: the code, which computer this is,
  the device that came last, and the picture. }
procedure ShowCode(Window, Message, ID, Time: Longword);
var
  Lines: TArrayOfString;
  Words: AnsiString;
begin
  if LoadStringFromFile(Folder + '\problem.txt', Words) then
    SayWords(Came, 'There is no code to show. ' + UTF8Decode(Words));
  if not LoadStringsFromFile(Folder + '\code.txt', Lines) or (GetArrayLength(Lines) < 3) then
    exit;
  if Lines[0] = Shown then
    exit;
  try
    Picture.Bitmap.LoadFromFile(Folder + '\code.bmp');
  except
    exit; { It is being replaced, and is there the next time. }
  end;
  Shown := Lines[0];
  Code.Caption := Lines[0];
  Where.Caption := Lines[1];
  if Lines[2] <> '' then
    Came.Caption := Lines[2] + ' is connected.';
end;

procedure StartShowing;
var
  Ended: Integer;
begin
  Folder := ExpandConstant('{tmp}\code');
  ForceDirectories(Folder);
  Exec(Server, 'pair -into "' + Folder + '"', '', SW_HIDE, ewNoWait, Ended);
  Timer := SetTimer(0, 0, 500, CreateCallback(@ShowCode));
end;

procedure StopShowing;
begin
  if Timer <> 0 then
    KillTimer(0, Timer);
  Timer := 0;
  { It ends by itself once its folder is gone. }
  if Folder <> '' then
    DelTree(Folder, True, True, True);
end;

{ Runs zeitboardd and gives back what it says went wrong, in words for a person. }
function Ask(const What: String): String;
var
  Report: String;
  Words: AnsiString;
  Ended: Integer;
begin
  Result := '';
  if IsUninstaller then
    Report := GetTempDir + 'zeitboard-server.txt'
  else
    Report := ExpandConstant('{tmp}\report.txt');
  DeleteFile(Report);
  if Exec(Server, What + ' -report "' + Report + '"', '', SW_HIDE, ewWaitUntilTerminated, Ended) and (Ended = 0) then
    exit;
  Result := 'The server''s program could not be started.';
  if LoadStringFromFile(Report, Words) then
    Result := UTF8Decode(Words);
  DeleteFile(Report);
  Log(Result);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Ended: Integer;
begin
  Result := '';
  if not InUse(Server) then
    exit;
  Exec(ExpandConstant('{sys}\net.exe'), 'stop ZeitBoardServer', '', SW_HIDE, ewWaitUntilTerminated, Ended);
  if not WaitUntilEnded(Server, 30) then
    Result := Stop('The server was not installed', 'The one that runs here did not stop. Restart this computer, then try again.');
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then begin
    Problem := Ask('setup');
    if Problem <> '' then
      SuppressibleMsgBox('The server is installed, but does not run yet.' + #13#10#13#10 + Problem, mbError, MB_OK, IDOK)
    else if not Updating and not WizardSilent then
      StartShowing;
  end;
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := (PageID = Ready.ID) and (Problem <> '');
end;

function GetCustomSetupExitCode: Integer;
begin
  Result := 0;
  if Problem <> '' then
    Result := 10;
end;

procedure DeinitializeSetup;
begin
  StopShowing;
end;

{ ---- removing }

function InitializeUninstall: Boolean;
var
  Records: Boolean;
begin
  Result := UninstallSilent;
  if Result then
    exit;
  Keeping := 'What it keeps stays on this computer, and is there again if you install the server later.';
  Deleting := 'Everything it keeps on this computer goes with it.';
  if AskToRemove('Remove ZeitBoard''s server', 'Delete everything it keeps as well', 'This cannot be undone. Your phone and other computers keep what they have.', Records) then
    RemoveNow(Records);
end;

procedure InitializeUninstallProgressForm;
begin
  DressRemoving('Removing the server', 'This takes a moment.');
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  What, Said: String;
begin
  if CurUninstallStep <> usUninstall then
    exit;
  if not FileExists(Server) then
    exit;
  What := 'remove';
  if RecordsGo then
    What := What + ' -delete-records';
  Said := Ask(What);
  if Said <> '' then
    SuppressibleMsgBox(Said, mbError, MB_OK, IDOK);
  WaitUntilEnded(Server, 10);
end;
