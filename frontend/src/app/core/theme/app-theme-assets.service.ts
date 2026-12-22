import { Injectable, computed, inject } from '@angular/core';
import { AppThemeId } from './app-theme';
import { AppThemeService } from './app-theme.service';

const CZ_LOGO = '/assets/icons/CZ/CZ_logo.webp';
const CZ_LOGO_BLACK = '/assets/icons/CZ/CZ_logo_black.webp';
const CZ_ZONE_HEADER_LOGO = '/assets/icons/CZ/CZ_logo_zone_header.webp';
const CZ_ZONE_HEADER_LOGO_BLACK = '/assets/icons/CZ/CZ_logo_zone_header_black.webp';
const CZ_CARDS_ICON = '/assets/icons/CZ/CZ_cards_icon.webp';
const CZ_CARDS_ICON_BLACK = '/assets/icons/CZ/CZ_cards_icon_black.webp';
const CZ_FOLDER = '/assets/images/folders/CZ_folder.png';
const CZ_FOLDER_BLACK = '/assets/images/folders/CZ_folder_black.png';
const CZ_FOLDER_OPENED = '/assets/images/folders/CZ_folder_opened.png';
const CZ_FOLDER_BLACK_OPENED = '/assets/images/folders/CZ_folder_black_opened.png';
const BLACK_CZ_ASSET_THEMES: readonly AppThemeId[] = ['candy-summoners'];

@Injectable({ providedIn: 'root' })
export class AppThemeAssetsService {
  private readonly appTheme = inject(AppThemeService);
  private readonly usesBlackCzAssets = computed(() => BLACK_CZ_ASSET_THEMES.includes(this.appTheme.themeId()));

  readonly czLogoUrl = computed(() => (this.usesBlackCzAssets() ? CZ_LOGO_BLACK : CZ_LOGO));
  readonly czZoneHeaderLogoUrl = computed(() =>
    this.usesBlackCzAssets() ? CZ_ZONE_HEADER_LOGO_BLACK : CZ_ZONE_HEADER_LOGO,
  );
  readonly czCardsIconUrl = computed(() => (this.usesBlackCzAssets() ? CZ_CARDS_ICON_BLACK : CZ_CARDS_ICON));
  readonly czFolderUrl = computed(() => (this.usesBlackCzAssets() ? CZ_FOLDER_BLACK : CZ_FOLDER));
  readonly czFolderOpenedUrl = computed(() =>
    this.usesBlackCzAssets() ? CZ_FOLDER_BLACK_OPENED : CZ_FOLDER_OPENED,
  );
}
