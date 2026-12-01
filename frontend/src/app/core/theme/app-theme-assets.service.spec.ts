import { DOCUMENT } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { AppThemeAssetsService } from './app-theme-assets.service';
import { AppThemeService } from './app-theme.service';

describe('AppThemeAssetsService', () => {
  let documentRef: Document;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({});
    documentRef = TestBed.inject(DOCUMENT);
    documentRef.documentElement.removeAttribute('data-theme');
  });

  afterEach(() => {
    localStorage.clear();
    documentRef.documentElement.removeAttribute('data-theme');
  });

  it('uses the regular CZ assets outside light CZ-logo themes', () => {
    const assets = TestBed.inject(AppThemeAssetsService);

    expect(assets.czLogoUrl()).toBe('/assets/icons/CZ/CZ_logo.webp');
    expect(assets.czZoneHeaderLogoUrl()).toBe('/assets/icons/CZ/CZ_logo_zone_header.webp');
    expect(assets.czCardsIconUrl()).toBe('/assets/icons/CZ/CZ_cards_icon.webp');
    expect(assets.czFolderUrl()).toBe('/assets/images/folders/CZ_folder.png');
  });

  it('uses black CZ assets for Candy Summoners only', () => {
    const appTheme = TestBed.inject(AppThemeService);
    const assets = TestBed.inject(AppThemeAssetsService);

    appTheme.selectTheme('candy-summoners');

    expect(assets.czLogoUrl()).toBe('/assets/icons/CZ/CZ_logo_black.webp');
    expect(assets.czZoneHeaderLogoUrl()).toBe('/assets/icons/CZ/CZ_logo_zone_header_black.webp');
    expect(assets.czCardsIconUrl()).toBe('/assets/icons/CZ/CZ_cards_icon_black.webp');
    expect(assets.czFolderUrl()).toBe('/assets/images/folders/CZ_folder_black.png');

    appTheme.selectTheme('sunrise');

    expect(assets.czLogoUrl()).toBe('/assets/icons/CZ/CZ_logo.webp');
    expect(assets.czZoneHeaderLogoUrl()).toBe('/assets/icons/CZ/CZ_logo_zone_header.webp');
    expect(assets.czCardsIconUrl()).toBe('/assets/icons/CZ/CZ_cards_icon.webp');
    expect(assets.czFolderUrl()).toBe('/assets/images/folders/CZ_folder.png');

    appTheme.selectTheme('treasure-tavern');

    expect(assets.czLogoUrl()).toBe('/assets/icons/CZ/CZ_logo.webp');
    expect(assets.czZoneHeaderLogoUrl()).toBe('/assets/icons/CZ/CZ_logo_zone_header.webp');
    expect(assets.czCardsIconUrl()).toBe('/assets/icons/CZ/CZ_cards_icon.webp');
    expect(assets.czFolderUrl()).toBe('/assets/images/folders/CZ_folder.png');
  });
});
