let currentLanguage = "en";
const english = {
  自动安装到此资料: "Install automatically in this profile",
  安装待加载扩展: "Install pending extensions",
  等待在浏览器中加载: "Waiting for browser installation",
  打开扩展管理页: "Open extensions page",
  "默认使用现有用户资料。下载后可从扩展管理页加载，已安装的扩展可在同一页面重新加载。":
    "Use your existing profile. Open the browser’s extensions page to load a downloaded extension or reload an installed one.",
  检查更新: "Check updates",
  更新此扩展: "Update",
  可更新: "Update available",
  检查软件更新: "Check app updates",
  下载安装版: "Download installer",
  下载新版: "Download update",
  查看说明: "Release notes",
  "正在检查…": "Checking…",
  已安装: "Installed",
  最新: "Latest",
  未安装: "Not installed",
  未检查: "Not checked",
  安装包: "Package",
  自动识别: "Auto-detect",
  预览安装包: "Preview assets",
  "选择安装包：": "Choose asset:",
  "未在最新 Release 中找到 ZIP 文件": "No ZIP assets found in the latest release.",
  "留空自动识别，或如 *_chrome.zip": "Leave blank to auto-detect, or e.g. *_chrome.zip",
  "已复制 ✓": "Copied ✓",
  "仅取消托管（保留扩展）": "Stop managing (keep installed)",
  移除并卸载: "Remove & uninstall",
  "部分扩展检查或同步失败，请查看下方卡片详情。":
    "Some extensions failed to check or sync. See the extension cards below for details.",
  "本机桥接端口被占用并已自动更换，如扩展未重连请在扩展管理页点击重新加载。":
    "Local bridge port was reassigned; reload extensions if they do not reconnect.",
  编辑: "Edit",
  保存: "Save",
  取消: "Cancel",
  关闭: "Close",
  仓库: "Repository",
  扩展管理: "Extensions",
  浏览器: "Browsers",
  同步设置: "Sync settings",
  后台运行中: "Running in the background",
  "关闭此页面后，托盘程序会继续自动同步。":
    "Automatic sync continues from the system tray after this page is closed.",
  你的浏览器工具箱: "Your browser toolkit",
  立即同步: "Sync now",
  "正在连接管理程序…": "Connecting to AddonBridge…",
  "GitHub 扩展": "GitHub extensions",
  添加扩展: "Add extension",
  "从 GitHub Release 获取 Chrome 成品 ZIP，自动跟踪最新稳定版本。":
    "Install Chrome ZIP packages from GitHub Releases and follow the latest stable version.",
  "GitHub 仓库": "GitHub repository",
  安装包匹配规则: "Release asset pattern",
  浏览器用户资料: "Browser profiles",
  自动同步: "Automatic synchronization",
  重启浏览器: "Restart browser",
  "随系统启动 AddonBridge": "Start AddonBridge with the system",
  "检查扩展更新，并同步已开启的插件设置。":
    "Check for extension updates and synchronize settings you have enabled.",
  暂停自动同步: "Pause automatic sync",
  恢复自动同步: "Resume automatic sync",
  自动同步已暂停: "Automatic sync paused",
  "同步间隔（分钟）": "Sync interval (minutes)",
  保存间隔: "Save interval",
  未连接: "Not connected",
  已连接: "Connected",
  "导出的同步文件包含完整凭据，可导入到其他电脑快速连接。请妥善保管该文件。":
    "The exported file contains complete sync credentials. Import it on another computer for quick setup. Keep the file private.",
  共享加密密码: "Shared encryption password",
  "具有 Gist 读写权限": "Token with Gist read/write access",
  "至少 12 个字符": "At least 12 characters",
  保存到系统凭据库: "Remember in the system credential store",
  保存凭据: "Save credentials",
  "导出完整同步配置（含 Token）": "Export full sync config (includes token)",
  导入完整同步配置: "Import full sync config",
  "导入将替换当前的 Gist、GitHub Token、同步密码和浏览器清单，是否继续？":
    "Importing will replace the current Gist, GitHub token, sync password, and browser list. Continue?",
  "同步配置文件无效或无法读取": "The sync config file is invalid or unreadable.",
  "已有 Gist ID": "Existing Gist ID",
  "粘贴另一台电脑的 Gist ID": "Paste the Gist ID from your other computer",
  "连接 Gist": "Connect Gist",
  "创建 Gist": "Create Gist",
  "扩展设置同步支持 chrome.storage.local 和 chrome.storage.sync。每个扩展可单独开启，可能包含该扩展的历史记录或登录状态。":
    "Settings sync supports chrome.storage.local and chrome.storage.sync. Enable it per extension. These settings may include extension history or sign-in state.",
  语言: "Language",
  跟随系统: "System language",
  "本机管理 · 加密同步": "Local management · Encrypted sync",
  "添加一个 GitHub 扩展，再到“浏览器”启动 Chrome 或 Brave。":
    "Add a GitHub extension, then configure Chrome or Brave under Browsers.",
  同步扩展设置: "Sync extension settings",
  移除: "Remove",
  个扩展: "extensions",
  等待浏览器连接: "Waiting for the browser",
  等待重新加载: "Waiting for reload",
  复制目录: "Copy folder",
  请选中上方目录并复制: "Select and copy the folder path above.",
  已添加: "Configured",
  已检测到: "Detected",
  未检测到: "Not detected",
  "使用程序创建的独立资料目录。":
    "Use a separate profile created by AddonBridge.",
  "使用现有的登录状态、书签和扩展。":
    "Use your existing sign-ins, bookmarks and extensions.",
  "现有用户资料（默认）": "Existing profile (default)",
  程序专用资料: "Separate managed profile",
  应用资料选择: "Apply profile",
  打开所选资料: "Open selected profile",
  添加浏览器: "Add browser",
  "正在处理，请稍候…": "Working, please wait…",
  尚未同步: "No synchronization yet",
  上次同步: "Last synchronization",
  "凭据已就绪。密码和 Token 不会回显。":
    "Credentials are ready. The token and password are never displayed.",
  "尚未设置同步凭据。": "Sync credentials have not been configured.",
  准备就绪: "Ready",
  操作完成: "Operation completed",
  同步已完成: "Synchronization completed",
  凭据已设置: "Credentials saved",
  请先添加浏览器: "Add the browser first.",
  请等待当前操作完成: "Wait for the current operation to finish.",
  "正在处理上一项操作，请稍后再试":
    "Another operation is running. Please try again shortly.",
  "请填写 Token，以及至少 12 个字符的密码":
    "Enter a token and a password containing at least 12 characters.",
  "系统凭据库保存失败，可取消记住后仅在本次使用":
    "The system credential store could not save these credentials. Uncheck Remember to use them for this session.",
  无法删除之前保存的系统凭据: "Could not remove previously saved credentials.",
  请从托盘重新打开管理面板: "Reopen the dashboard from the system tray.",
};
function t(text) {
  return currentLanguage === "zh-CN"
    ? text
    : english[String(text).trim()] || text;
}
const originalText = new WeakMap();
const originalPlaceholder = new WeakMap();
function translatePage() {
  document.documentElement.lang = currentLanguage;
  document.title = `AddonBridge · ${t("扩展管理")}`;
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode;
    if (node.parentElement.closest("#extension-list, #browser-list, #error, #add-asset-preview, #self-update, #app-version, #self-update-status"))
      continue;
    if (!originalText.has(node)) originalText.set(node, node.textContent);
    const original = originalText.get(node);
    node.textContent = original.replace(original.trim(), t(original.trim()));
  }
  for (const node of document.querySelectorAll("[placeholder]")) {
    if (!originalPlaceholder.has(node))
      originalPlaceholder.set(node, node.placeholder);
    node.placeholder = t(originalPlaceholder.get(node));
  }
  const selected = document.querySelector("[data-tab].selected");
  if (selected)
    document.getElementById("heading").textContent = selected.textContent;
}
