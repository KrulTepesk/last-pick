// Ícone, manifesto e versão do LastPick.exe.
fn main() {
    println!("cargo:rerun-if-changed=instalador/icone.ico");
    println!("cargo:rerun-if-env-changed=LASTPICK_VERSAO");
    if std::env::var("CARGO_CFG_TARGET_OS").as_deref() != Ok("windows") {
        return;
    }
    let v = std::env::var("LASTPICK_VERSAO").ok().filter(|v| !v.is_empty()).unwrap_or_else(|| std::env::var("CARGO_PKG_VERSION").unwrap());
    let n: Vec<u64> = v.split('.').map(|x| x.parse().unwrap_or(0)).chain([0; 4]).take(4).collect();
    let num = n[0] << 48 | n[1] << 32 | n[2] << 16 | n[3];
    let mut r = winresource::WindowsResource::new();
    r.set_icon("instalador/icone.ico")
        .set_language(0x0416)
        .set("FileDescription", "Last Pick")
        .set("ProductName", "Last Pick")
        .set("OriginalFilename", "LastPick.exe")
        .set("FileVersion", &v)
        .set("ProductVersion", &v)
        .set_version_info(winresource::VersionInfo::FILEVERSION, num)
        .set_version_info(winresource::VersionInfo::PRODUCTVERSION, num)
        .set_manifest(
            r#"<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
<assemblyIdentity type="win32" name="LastPick" version="1.0.0.0" processorArchitecture="*"/>
<description>Last Pick</description>
<compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility>
<application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
<dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true</dpiAware>
<dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">permonitorv2,system</dpiAwareness>
</windowsSettings></application>
<trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo>
<dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
</assembly>"#,
        );
    r.compile().expect("recursos do .exe");
}
