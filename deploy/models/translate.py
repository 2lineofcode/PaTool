"""Prepare translation and sentence-boundary models without starting HTTP workers."""
from argostranslate import package
from libretranslate.init import check_and_install_models
from minisbd import download_models

required = {("en", "id"), ("id", "en")}
installed = {(p.from_code, p.to_code) for p in package.get_installed_packages()}
check_and_install_models(load_only_lang_codes=["en", "id"], update=not required.issubset(installed))
download_models(["en", "id"], print)
installed = {(p.from_code, p.to_code) for p in package.get_installed_packages()}
if not required.issubset(installed):
    raise RuntimeError("LibreTranslate EN/ID models are incomplete")
print("LibreTranslate EN/ID and sentence-boundary models ready")
