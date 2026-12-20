export function HolidayControls({ russian = false }: { russian?: boolean }) {
  return (
    <label className="season-control">
      <span aria-hidden="true">✦</span>
      <select data-season-select aria-label={russian ? "Праздничное оформление" : "Holiday appearance"} defaultValue="calendar">
        <option value="calendar">{russian ? "По календарю" : "By calendar"}</option>
        <option value="off">{russian ? "Без украшений" : "No decorations"}</option>
        <option value="snow">{russian ? "Первый снег" : "First Snow"}</option>
        <option value="night">{russian ? "Новогодняя ночь" : "New Year Night"}</option>
      </select>
    </label>
  );
}

export function HolidayArt() {
  return (
    <picture className="season-art">
      <source media="(max-width: 720px)" srcSet="/seasonal/winter-mobile.webp" type="image/webp" width={900} height={1125} />
      <source media="(max-width: 720px)" srcSet="/seasonal/winter-mobile.jpg" width={900} height={1125} />
      <source srcSet="/seasonal/winter-desktop.webp" type="image/webp" width={1600} height={900} />
      <img src="/seasonal/winter-desktop.jpg" width={1600} height={900} alt="" loading="lazy" />
    </picture>
  );
}
