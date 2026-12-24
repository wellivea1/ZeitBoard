; What both setup files share: ZeitBoard's paper, name and type, and where things
; stand on a page (ADR-0093). zeitboard.iss and server.iss include it.

#ifndef Version
  #error Build this with: go run ./cmd/zb build setup (in tools)
#endif

#define Site "https://github.com/wellivea1/ZeitBoard"
#define AppGuid "{{6A1B0E6B-6F0E-4E0B-9C55-2D7E1D4C9A31}"
#define ServerGuid "{{0F6C7C39-7B0B-4B0F-8F63-5A5E0B8D1F72}"

[Setup]
AppVersion={#Version}
VersionInfoVersion={#Version}
AppPublisher=ZeitBoard
AppPublisherURL={#Site}
AppSupportURL={#Site}/issues
AppUpdatesURL={#Site}/releases
AppCopyright=MIT License
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
Compression=lzma2/max
SolidCompression=yes
; One page of our own says and asks everything.
DisableWelcomePage=yes
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
DisableFinishedPage=yes
; The program is asked to close, rather than closed.
CloseApplications=no
RestartApplications=no
UninstallFilesDir={app}\uninstall
#ifdef Signed
; By the program that ZEITBOARD_SIGN names, see tools/cmd/zb/signing.go.
SignTool=zeitboard
SignedUninstaller=yes
#endif
SetupIconFile=..\..\apps\desktop\build\windows\icon.ico
WizardStyle=modern dynamic
WizardBackColor=#F2EEE5
WizardBackColorDynamicDark=#151619

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"

[Files]
; Setup shows these before anything is installed, and removing shows them again.
Source: "look\logo*.png"; DestDir: "{app}\uninstall"; Flags: ignoreversion
Source: "..\..\apps\android\app\src\main\res\font\newsreader.ttf"; DestDir: "{app}\uninstall"; Flags: ignoreversion

[Code]
const
  { Sizes are those of the drawing, for a screen at Windows' usual scale. }
  FootHeight = 68;
  Edge = 44;
  LogoTop = 34;
  LogoHeight = 36;
  PageTop = 96;
  Beside = 16; { From the edge of a box to the words beside it. }
  ButtonWidth = 104;
  ButtonHeight = 34;

var
  Lettering: String;
  Working, Stopped: TNewStaticText; { On the page before installing. }
  Rail, Ink: TPanel;

function GetDpiForSystem: Integer;
  external 'GetDpiForSystem@user32.dll stdcall';
function AddFontResourceEx(Name: String; Flags, Reserved: Longword): Integer;
  external 'AddFontResourceExW@gdi32.dll stdcall';

{ A size of the drawing on this screen. }
function Px(Size: Integer): Integer;
begin
  Result := (Size * GetDpiForSystem + 48) div 96;
end;

{ A file of the look: unpacked for setup, and installed for removing. }
function LookFile(const Name: String): String;
begin
  if IsUninstaller then
    Result := ExpandConstant('{app}\uninstall\') + Name
  else begin
    Result := ExpandConstant('{tmp}\') + Name;
    if not FileExists(Result) then
      ExtractTemporaryFile(Name);
  end;
end;

{ ZeitBoard's own type, for this window alone. }
procedure LoadLettering;
begin
  Lettering := 'Georgia';
  try
    if AddFontResourceEx(LookFile('newsreader.ttf'), $10, 0) > 0 then
      Lettering := 'Newsreader';
  except
    Log(GetExceptionMessage);
  end;
end;

procedure PutLogo(Parent: TWinControl);
var
  Logo: TBitmapImage;
  Name: String;
  Height: Integer;
begin
  { It is drawn for each of Windows' own scales, and not between them. }
  Height := Px(LogoHeight);
  if Height > 108 then
    Height := 108;
  if Height > 72 then
    Height := (Height div 18) * 18
  else
    Height := (Height div 9) * 9;
  Name := 'logo-';
  if IsDarkInstallMode then
    Name := 'logo-on-dark-';
  Logo := TBitmapImage.Create(Parent);
  Logo.Parent := Parent;
  Logo.AutoSize := True;
  Logo.BackColor := clNone;
  Logo.Left := Px(Edge);
  Logo.Top := Px(LogoTop);
  try
    Logo.PngImage.LoadFromFile(LookFile(Name + IntToStr(Height) + '.png'));
  except
    Log(GetExceptionMessage);
  end;
end;

procedure SayWords(Text: TNewStaticText; const Words: String);
begin
  Text.Caption := Words;
  Text.AdjustHeight;
end;

function PutText(Parent: TWinControl; const Face: String; Size: Integer; const Words: String; Left, Top, Width: Integer): TNewStaticText;
begin
  Result := TNewStaticText.Create(Parent);
  Result.Parent := Parent;
  Result.AutoSize := False;
  Result.WordWrap := True;
  Result.ShowAccelChar := False;
  if Face <> '' then
    Result.Font.Name := Face;
  Result.Font.Size := Size;
  Result.SetBounds(Px(Left), Px(Top), Px(Width), Px(20));
  SayWords(Result, Words);
end;

function PutWords(Parent: TWinControl; const Words: String; Left, Top, Width: Integer): TNewStaticText;
begin
  Result := PutText(Parent, '', 10, Words, Left, Top, Width);
end;

function PutHeading(Parent: TWinControl; const Words: String; Left, Top, Width: Integer): TNewStaticText;
begin
  { Its letters stand low in their line. }
  Result := PutText(Parent, Lettering, 18, Words, Left, Top - 6, Width);
end;

{ What matters less than the words above it. }
function PutQuiet(Parent: TWinControl; const Words: String; Left, Top, Width: Integer): TNewStaticText;
begin
  Result := PutText(Parent, '', 9, Words, Left, Top, Width);
  if HighContrastActive then
    exit;
  Result.StyleElements := [seClient, seBorder];
  if IsDarkInstallMode then
    Result.Font.Color := StrToColor('#ABA391')
  else
    Result.Font.Color := StrToColor('#5C564C');
end;

function PutPanel(Parent: TWinControl; const Colour: String): TPanel;
begin
  Result := TPanel.Create(Parent);
  Result.Parent := Parent;
  Result.BevelOuter := bvNone;
  Result.StyleElements := [];
  Result.ParentBackground := False;
  Result.Color := StrToColor(Colour);
end;

{ The line above the foot, where Windows would draw a groove. }
procedure PutLine(Parent: TWinControl; Top, Width: Integer);
var
  Line: TPanel;
begin
  if IsDarkInstallMode then
    Line := PutPanel(Parent, '#4A463F')
  else
    Line := PutPanel(Parent, '#C4BBA8');
  Line.SetBounds(0, Top, Width, 1);
end;

{ The wizard's window without its own headings: the logo, a page and a foot. }
procedure DressWizard;
var
  Foot: Integer;
begin
  LoadLettering;
  Foot := WizardForm.ClientHeight - Px(FootHeight);
  WizardForm.MainPanel.Visible := False;
  WizardForm.Bevel1.Visible := False;
  WizardForm.BeveledLabel.Visible := False;
  WizardForm.Bevel.Visible := False;
  PutLine(WizardForm, Foot, WizardForm.ClientWidth);
  WizardForm.OuterNotebook.SetBounds(0, 0, WizardForm.ClientWidth, Foot);
  WizardForm.InnerNotebook.SetBounds(0, Px(PageTop), WizardForm.ClientWidth, Foot - Px(PageTop));
  WizardForm.CancelButton.SetBounds(WizardForm.ClientWidth - Px(24 + ButtonWidth), Foot + Px(17), Px(ButtonWidth), Px(ButtonHeight));
  WizardForm.NextButton.SetBounds(WizardForm.CancelButton.Left - Px(10 + ButtonWidth), Foot + Px(17), Px(ButtonWidth), Px(ButtonHeight));
  PutLogo(WizardForm.InnerPage);
end;

{ The words at the left of the foot. }
function PutFoot(Form: TSetupForm; const Words: String): TNewStaticText;
begin
  Result := PutQuiet(Form, Words, Edge, 0, 300);
  Result.Top := Form.ClientHeight - Px(FootHeight) + (Px(FootHeight) - Result.Height) div 2;
end;

{ A bar in ZeitBoard's ink over Windows' green one, which stays for a screen
  reader to find. In high contrast there is only Windows' own. }
procedure PutBar;
var
  Dark: Boolean;
begin
  WizardForm.ProgressGauge.SetBounds(Px(Edge), Px(110), WizardForm.ClientWidth - 2 * Px(Edge), Px(6));
  if HighContrastActive then
    exit;
  Dark := IsDarkInstallMode;
  if Dark then
    Rail := PutPanel(WizardForm.InstallingPage, '#4A463F')
  else
    Rail := PutPanel(WizardForm.InstallingPage, '#D0C8B6');
  Rail.SetBounds(WizardForm.ProgressGauge.Left, WizardForm.ProgressGauge.Top, WizardForm.ProgressGauge.Width, WizardForm.ProgressGauge.Height);
  if Dark then
    Ink := PutPanel(Rail, '#EBE5D6')
  else
    Ink := PutPanel(Rail, '#1B2740');
  Ink.SetBounds(0, 0, 0, Rail.Height);
end;

procedure CurInstallProgressChanged(CurProgress, MaxProgress: Integer);
begin
  if (Ink <> nil) and (MaxProgress > 0) then
    Ink.Width := Round(1.0 * Rail.Width * CurProgress / MaxProgress);
end;

{ Setup's own two pages while it works: before anything is changed, and while it
  is. The words of the second come back, for what takes longer. }
function PutWorking(const Heading, Words: String): TNewStaticText;
begin
  WizardForm.PreparingErrorBitmapImage.Visible := False;
  Stopped := PutHeading(WizardForm.PreparingPage, Heading, Edge, 0, 532);
  Working := PutWords(WizardForm.PreparingPage, Words, Edge, 46, 532);
  WizardForm.PreparingLabel.Font.Size := 10;
  WizardForm.PreparingLabel.SetBounds(Px(Edge), Px(46), Px(532), Px(120));
  WizardForm.StatusLabel.Visible := False;
  WizardForm.FilenameLabel.Visible := False;
  PutHeading(WizardForm.InstallingPage, Heading, Edge, 0, 532);
  Result := PutWords(WizardForm.InstallingPage, Words, Edge, 46, 532);
  PutBar;
end;

{ Has the first of those pages say that nothing came of it, if there is a reason. }
function Stop(const Heading, Reason: String): String;
begin
  Result := Reason;
  if Reason = '' then
    exit;
  SayWords(Stopped, Heading);
  Working.Visible := False;
  WizardForm.CancelButton.Caption := 'Close';
end;

{ Whether a program runs, which is when Windows lets nobody write to it. }
function InUse(const Path: String): Boolean;
var
  Stream: TFileStream;
begin
  Result := False;
  if not FileExists(Path) then
    exit;
  try
    Stream := TFileStream.Create(Path, fmOpenReadWrite);
    Stream.Free;
  except
    Result := True;
  end;
end;

function WaitUntilEnded(const Path: String; Seconds: Integer): Boolean;
var
  Tries: Integer;
begin
  Tries := Seconds * 4;
  while InUse(Path) and (Tries > 0) do begin
    Sleep(250);
    Tries := Tries - 1;
  end;
  Result := not InUse(Path);
end;

{ How another version stands to the one this file installs. }
const
  Uninstalls = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\';
  AppKey = '{#Copy(AppGuid, 2)}_is1';
  ServerKey = '{#Copy(ServerGuid, 2)}_is1';

  Nothing = 0;
  Older = 1;
  Same = 2;
  Later = 3;

function Compared(const Version: String): Integer;
var
  Mine, Theirs: Int64;
  Order: Integer;
begin
  Result := Same;
  if not StrToVersion('{#Version}', Mine) or not StrToVersion(Version, Theirs) then
    exit;
  Order := ComparePackedVersion(Theirs, Mine);
  if Order < 0 then
    Result := Older
  else if Order > 0 then
    Result := Later;
end;

{ What of ZeitBoard is on this computer, and which version. }
function Here(Root: Integer; const Key: String; var Version: String): Integer;
begin
  Result := Nothing;
  if RegQueryStringValue(Root, Uninstalls + Key, 'DisplayVersion', Version) then
    Result := Compared(Version);
end;

var
  Keeping, Deleting: String;
  Fate: TNewStaticText;

procedure SayFate(Sender: TObject);
begin
  if TNewCheckBox(Sender).Checked then
    SayWords(Fate, Deleting)
  else
    SayWords(Fate, Keeping);
end;

{ The page shown when something is removed. It gives back whether to go on, and
  whether the records go too. }
function AskToRemove(const Heading, Tick, Warning: String; var Records: Boolean): Boolean;
var
  Form: TSetupForm;
  Box: TNewCheckBox;
  Stay, Go: TNewButton;
  Foot, Top: Integer;
begin
  LoadLettering;
  Form := CreateCustomForm(Px(620), Px(420), True, True);
  try
    Form.ClientWidth := Px(620);
    Form.ClientHeight := Px(420);
    Form.Caption := Heading;
    Form.Position := poScreenCenter;
    PutLogo(Form);
    PutHeading(Form, Heading, Edge, PageTop, 532);
    Fate := PutWords(Form, Keeping, Edge, PageTop + 46, 532);
    Top := PageTop + 46 + 62;
    Box := TNewCheckBox.Create(Form);
    Box.Parent := Form;
    Box.Font.Size := 10;
    Box.Caption := Tick;
    Box.SetBounds(Px(Edge), Px(Top), Px(532), Px(22));
    Box.OnClick := @SayFate;
    PutQuiet(Form, Warning, Edge + Beside, Top + 23, 512);
    Foot := Form.ClientHeight - Px(FootHeight);
    PutLine(Form, Foot, Form.ClientWidth);
    PutFoot(Form, 'Version {#Version}');
    Stay := TNewButton.Create(Form);
    Stay.Parent := Form;
    Stay.Caption := 'Cancel';
    Stay.Cancel := True;
    Stay.Default := True;
    Stay.ModalResult := mrCancel;
    Stay.SetBounds(Form.ClientWidth - Px(24 + ButtonWidth), Foot + Px(17), Px(ButtonWidth), Px(ButtonHeight));
    Go := TNewButton.Create(Form);
    Go.Parent := Form;
    Go.Caption := 'Remove';
    Go.ModalResult := mrOk;
    Go.SetBounds(Stay.Left - Px(10 + ButtonWidth), Stay.Top, Stay.Width, Stay.Height);
    Form.ActiveControl := Stay;
    Result := Form.ShowModal = mrOk;
    Records := Box.Checked;
  finally
    Form.Free;
  end;
end;

{ Removing starts again without questions, once ours is answered. }
procedure RemoveNow(Records: Boolean);
var
  Options: String;
  Code: Integer;
begin
  Options := '/SILENT';
  if Records then
    Options := Options + ' /RECORDS=delete';
  Exec(ExpandConstant('{uninstallexe}'), Options, '', SW_SHOWNORMAL, ewNoWait, Code);
end;

function RecordsGo: Boolean;
begin
  Result := ExpandConstant('{param:records|keep}') = 'delete';
end;

procedure DressRemoving(const Heading, Words: String);
var
  Form: TUninstallProgressForm;
begin
  LoadLettering;
  Form := UninstallProgressForm;
  Form.MainPanel.Visible := False;
  Form.Bevel1.Visible := False;
  Form.Bevel.Visible := False;
  Form.BeveledLabel.Visible := False;
  Form.CancelButton.Visible := False;
  Form.StatusLabel.Visible := False;
  Form.OuterNotebook.SetBounds(0, 0, Form.ClientWidth, Form.ClientHeight);
  Form.InnerNotebook.SetBounds(0, Px(PageTop), Form.ClientWidth, Form.ClientHeight - Px(PageTop));
  PutLogo(Form.InnerPage);
  PutHeading(Form.InstallingPage, Heading, Edge, 0, 532);
  PutWords(Form.InstallingPage, Words, Edge, 46, 532);
  Form.ProgressBar.Visible := False;
end;
