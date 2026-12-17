@echo off
rem XenoAtlas Korean patch: uninstall (removes only what the patch made)
for %%f in ("%~dp0*.exe") do set "KO=%%f"
if not defined KO (echo patch program not found in this folder & pause & exit /b 1)
"%KO%" --uninstall
