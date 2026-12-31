$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
trap {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 1
}
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
Add-Type -AssemblyName System.Windows.Forms
Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;

public static class AddonBridgeWindows {
    private delegate bool EnumWindow(IntPtr window, IntPtr value);
    [DllImport("user32.dll")] private static extern bool EnumWindows(EnumWindow callback, IntPtr value);
    [DllImport("user32.dll")] private static extern bool EnumChildWindows(IntPtr parent, EnumWindow callback, IntPtr value);
    [DllImport("user32.dll")] private static extern IntPtr GetWindow(IntPtr window, uint relation);
    [DllImport("user32.dll")] private static extern bool IsWindowVisible(IntPtr window);
    [DllImport("user32.dll")] private static extern bool IsWindowEnabled(IntPtr window);
    [DllImport("user32.dll")] private static extern int GetDlgCtrlID(IntPtr window);
    [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
    [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr window);
    [StructLayout(LayoutKind.Sequential)]
    private struct Point { public int X; public int Y; }
    [StructLayout(LayoutKind.Sequential)]
    private struct Rect { public int Left; public int Top; public int Right; public int Bottom; }
    [DllImport("user32.dll")] private static extern IntPtr WindowFromPoint(Point point);
    [DllImport("user32.dll")] private static extern bool GetWindowRect(IntPtr window, out Rect rect);
    [DllImport("user32.dll")] public static extern bool IsWindow(IntPtr window);
    [DllImport("user32.dll")] private static extern IntPtr GetAncestor(IntPtr window, uint flags);
    [DllImport("user32.dll")] private static extern bool SetCursorPos(int x, int y);
    [DllImport("user32.dll")] private static extern bool GetCursorPos(out Point point);
    [DllImport("user32.dll")] private static extern void mouse_event(uint flags, uint x, uint y, uint data, UIntPtr extra);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    private static extern int GetClassName(IntPtr window, StringBuilder result, int capacity);
    [DllImport("user32.dll", CharSet = CharSet.Unicode, EntryPoint = "SendMessageTimeoutW")]
    private static extern IntPtr SendText(IntPtr target, uint message, IntPtr param, string text,
        uint flags, uint timeout, out IntPtr result);

    public static bool SelectFolder(IntPtr dialog, string directory) {
        IntPtr field = IntPtr.Zero;
        IntPtr select = IntPtr.Zero;
        EnumChildWindows(dialog, (window, unused) => {
            if (!IsWindowVisible(window) || !IsWindowEnabled(window)) return true;
            var className = new StringBuilder(32);
            GetClassName(window, className, className.Capacity);
            int id = GetDlgCtrlID(window);
            if (className.ToString() == "Edit" && (id == 1152 || id == 1148)) field = window;
            if (className.ToString() == "Button" && id == 1) select = window;
            return field == IntPtr.Zero || select == IntPtr.Zero;
        }, IntPtr.Zero);
        if (field == IntPtr.Zero || select == IntPtr.Zero) return false;
        IntPtr result;
        // WM_SETTEXT updates the native folder input.
        if (SendText(field, 0x000c, IntPtr.Zero, directory, 2, 3000, out result) == IntPtr.Zero ||
            result == IntPtr.Zero) throw new InvalidOperationException("Could not enter the extension folder.");
        SetForegroundWindow(dialog);
        Rect bounds;
        if (!GetWindowRect(select, out bounds) ||
            !ClickInWindow(dialog, (bounds.Left + bounds.Right) / 2, (bounds.Top + bounds.Bottom) / 2))
            throw new InvalidOperationException("Could not activate Select Folder in the installation dialog.");
        return true;
    }

    public static bool ClickInWindow(IntPtr owner, int x, int y) {
        if (GetForegroundWindow() != owner ||
            GetAncestor(WindowFromPoint(new Point { X = x, Y = y }), 2) != owner) return false;
        Point previous;
        bool hasPrevious = GetCursorPos(out previous);
        if (!SetCursorPos(x, y)) return false;
        try {
            if (GetForegroundWindow() != owner) return false;
            mouse_event(2, 0, 0, 0, UIntPtr.Zero);
            mouse_event(4, 0, 0, 0, UIntPtr.Zero);
            return true;
        } finally {
            if (hasPrevious) SetCursorPos(previous.X, previous.Y);
        }
    }

    public static IntPtr[] OwnedDialogs(IntPtr owner) {
        var results = new List<IntPtr>();
        EnumWindows((window, unused) => {
            if (!IsWindowVisible(window)) return true;
            var className = new StringBuilder(32);
            GetClassName(window, className, className.Capacity);
            if (className.ToString() != "#32770") return true;
            for (var parent = GetWindow(window, 4); parent != IntPtr.Zero; parent = GetWindow(parent, 4)) {
                if (parent == owner) {
                    results.Add(window);
                    break;
                }
            }
            return true;
        }, IntPtr.Zero);
        return results.ToArray();
    }
}
'@

$exe = $env:ADDONBRIDGE_INSTALL_EXE
$profileDirectory = $env:ADDONBRIDGE_INSTALL_PROFILE
$directory = $env:ADDONBRIDGE_INSTALL_DIR
if ($profileDirectory -notmatch '^(Default|Profile [0-9]+)$' -or !(Test-Path -LiteralPath (Join-Path $directory 'manifest.json') -PathType Leaf)) {
    throw 'Invalid browser profile or extension directory.'
}
$root = [System.Windows.Automation.AutomationElement]::RootElement
$any = [System.Windows.Automation.Condition]::TrueCondition
$children = [System.Windows.Automation.TreeScope]::Children
$descendants = [System.Windows.Automation.TreeScope]::Descendants

function Find-Control($parent, $property, [string[]]$names, $type) {
    $typeCondition = [System.Windows.Automation.PropertyCondition]::new(
        [System.Windows.Automation.AutomationElement]::ControlTypeProperty, $type)
    foreach ($name in $names) {
        $valueCondition = [System.Windows.Automation.PropertyCondition]::new($property, $name)
        $condition = [System.Windows.Automation.AndCondition]::new($typeCondition, $valueCondition)
        foreach ($item in $parent.FindAll($descendants, $condition)) {
            if ($item.Current.IsEnabled -and !$item.Current.IsOffscreen) { return $item }
        }
    }
}

function Browser-Windows {
    foreach ($window in $root.FindAll($children, $any)) {
        try {
            $process = Get-Process -Id $window.Current.ProcessId -ErrorAction Stop
            if ($process.Path -ieq $exe -and $window.Current.NativeWindowHandle) { $window }
        } catch [System.Windows.Automation.ElementNotAvailableException] {
        } catch [Microsoft.PowerShell.Commands.ProcessCommandException] {
        }
    }
}

function Wait-For([scriptblock]$find, [string]$message) {
    $deadline = [DateTime]::UtcNow.AddSeconds(15)
    do {
        $result = & $find
        if ($null -ne $result) { return $result }
        Start-Sleep -Milliseconds 250
    } while ([DateTime]::UtcNow -lt $deadline)
    throw $message
}

$nameProperty = [System.Windows.Automation.AutomationElement]::NameProperty
$idProperty = [System.Windows.Automation.AutomationElement]::AutomationIdProperty
$button = [System.Windows.Automation.ControlType]::Button
$edit = [System.Windows.Automation.ControlType]::Edit
$page = 'chrome://extensions/'
switch ([IO.Path]::GetFileName($exe)) {
    'brave.exe' { $page = 'brave://extensions/' }
    'msedge.exe' { $page = 'edge://extensions/' }
}
$before = @(Browser-Windows | ForEach-Object { $_.Current.NativeWindowHandle })
Start-Process -FilePath $exe -WindowStyle Normal -ArgumentList @('--new-window', ('--profile-directory="' + $profileDirectory + '"'), 'about:blank')
$window = Wait-For {
    $windows = @(Browser-Windows | Where-Object {
        $_.Current.ClassName -eq 'Chrome_WidgetWin_1' -and
        $_.Current.NativeWindowHandle -notin $before -and !$_.Current.IsOffscreen
    })
    if ($windows.Count -eq 1) { return $windows[0] }
} 'Could not identify the browser window opened for this installation.'
$owner = [IntPtr]$window.Current.NativeWindowHandle
$address = Wait-For {
    Find-Control $window $nameProperty @('Address and search bar','地址和搜索栏','地址栏和搜索栏','網址列和搜尋列') $edit
} 'The new browser window did not expose an address bar.'
[void][AddonBridgeWindows]::SetForegroundWindow($owner)
$address.SetFocus()
if ([AddonBridgeWindows]::GetForegroundWindow() -ne $owner) { throw 'The installation window did not enter the foreground.' }
$addressValue = $address.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern)
$addressValue.SetValue($page)
if ([AddonBridgeWindows]::GetForegroundWindow() -ne $owner) { throw 'The installation window lost focus.' }
[System.Windows.Forms.SendKeys]::SendWait('{ENTER}')
[void](Wait-For {
    $current = [System.Windows.Automation.AutomationElement]::FromHandle($owner)
    if ($current.Current.Name -notmatch '^(Extensions|扩展程序|扩展|擴充功能)(?:\s|$)') { return }
    $bar = Find-Control $current $nameProperty @('Address and search bar','地址和搜索栏','地址栏和搜索栏','網址列和搜尋列') $edit
    if ($bar) {
        $valuePattern = $bar.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern)
        if ($valuePattern.Current.Value -match '^(chrome|brave|edge)://extensions/?$') { return $true }
    }
} 'The new browser window did not navigate to its extensions page.')
$window = [System.Windows.Automation.AutomationElement]::FromHandle($owner)

function Find-Load {
    $control = Find-Control $window $idProperty @('loadUnpacked') $button
    if ($control) { return $control }
    Find-Control $window $nameProperty @('Load unpacked','加载未打包的扩展程序','加载已解压的扩展程序','加载解压缩的扩展','加载已解压的扩展') $button
}

$load = Find-Load
if (!$load) {
    $toggle = Wait-For {
        foreach ($type in @($button, [System.Windows.Automation.ControlType]::CheckBox)) {
            $control = Find-Control $window $idProperty @('devMode','dev-mode') $type
            if (!$control) {
                $control = Find-Control $window $nameProperty @('Developer mode','开发者模式','开发人员模式') $type
            }
            if ($control) { return $control }
        }
    } 'Developer mode is unavailable in the extensions window.'
    $pattern = $null
    if ($toggle.TryGetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern, [ref]$pattern)) {
        if ($pattern.Current.ToggleState -eq [System.Windows.Automation.ToggleState]::Off) { $pattern.Toggle() }
    } else {
        $toggle.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
    }
    $load = Wait-For { Find-Load } 'The browser did not expose Load unpacked.'
}

$beforeDialogs = @([AddonBridgeWindows]::OwnedDialogs($owner))
# Chromium may expose the action without making this WebUI button focusable.
# Send a normal click only if the accessibility hit target is the expected button.
[void][AddonBridgeWindows]::SetForegroundWindow($owner)
$point = $load.GetClickablePoint()
$hit = [System.Windows.Automation.AutomationElement]::FromPoint($point)
$walker = [System.Windows.Automation.TreeWalker]::RawViewWalker
while ($hit -and ![System.Windows.Automation.Automation]::Compare($load, $hit)) {
    $hit = $walker.GetParent($hit)
}
if (!$hit -or ![AddonBridgeWindows]::ClickInWindow($owner, [int]$point.X, [int]$point.Y)) {
    throw 'Load unpacked was not clickable in the foreground installation window.'
}
$dialogHandle = Wait-For {
    foreach ($handle in [AddonBridgeWindows]::OwnedDialogs($owner)) {
        if ($handle -in $beforeDialogs) { continue }
        if ([AddonBridgeWindows]::SelectFolder($handle, $directory)) { return $handle }
    }
} 'No usable folder picker was found for the extensions window.'
[void](Wait-For {
    if (![AddonBridgeWindows]::IsWindow($dialogHandle)) { return $true }
} 'The folder picker remained open after selection.')
