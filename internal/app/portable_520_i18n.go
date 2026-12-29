package app

func init() {
	// Portable mode auto-migration and data directory shortcut (#520)
	enText["打开数据目录"] = "Open Data Folder"
	enText["无法打开数据目录：%s"] = "Failed to open data folder: %s"
	enText["当前默认数据目录：%s（开启后自动迁移到程序目录 data 文件夹，重启生效）"] = "Default data folder: %s (auto-migrates to the app's data folder when enabled; restart to apply)"
	enText["当前便携数据目录：%s"] = "Portable data folder: %s"
	enText["当前数据目录：%s（重启后恢复默认数据目录）"] = "Current data folder: %s (default data folder will be restored after restart)"
	enText["已开启便携数据模式并迁移现有数据，重启 MyDouyin 后生效"] = "Portable data mode enabled and existing data migrated; restart MyDouyin to take effect"
	enText["数据目录"] = "Data Folder"
	enText["当前数据目录：%s（设置、登录态与缓存都在程序目录 data 文件夹）"] = "Data folder: %s (settings, sign-ins and cache all live in the data folder beside the program)"
	enText["当前数据目录：%s"] = "Data folder: %s"
	enText["程序位于只读目录，数据已回退到系统数据目录；将 OmniPlay 移至可写文件夹后数据将存放在程序目录 data 文件夹"] = "The program is in a read-only folder, so data fell back to the system data folder; move OmniPlay to a writable folder and data will live in the data folder beside it"
	enText["程序目录不可写，数据已回退到系统数据目录：%s"] = "The program folder is not writable, so data fell back to the system data folder: %s"
	enText["无法定位程序目录，已回退到系统数据目录"] = "Could not locate the program folder; data fell back to the system data folder"
}
