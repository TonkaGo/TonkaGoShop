export function init(sdk) {
  if (!sdk.SectionSubnav || !sdk.useState) {
    throw new Error("TonkaGoShop requires Studio section tabs");
  }
  const sections = [
    { key: "products", label: "Produkte", icon: "category", route: "/admin/plugins/shop/products" },
    { key: "orders", label: "Bestellungen", icon: "view_list", route: "/admin/plugins/shop/orders" },
    { key: "reservations", label: "Reservierungen", icon: "event", route: "/admin/plugins/shop/reservations" },
    { key: "shipping", label: "Versandarten", icon: "local_shipping", route: "/admin/plugins/shop/shipping" },
    { key: "discounts", label: "Rabatte", icon: "percent", route: "/admin/plugins/shop/discounts" },
    { key: "customers", label: "Kunden", icon: "people", route: "/admin/plugins/shop/customers" },
    { key: "payments", label: "Zahlungen", icon: "payment", route: "/admin/plugins/shop/payments" },
    { key: "currencies", label: "Währungen", icon: "currency_exchange", route: "/admin/plugins/shop/currencies" },
    { key: "redemptions", label: "Einlösungen", icon: "confirmation_number", route: "/admin/plugins/shop/redemptions" },
  ];

  function ShopPage() {
    const [active, setActive] = sdk.useState("products");
    const section = sections.find((item) => item.key === active);
    return sdk.h(sdk.Fragment, null,
      sdk.h(sdk.SectionSubnav, {
        items: sections, activeKey: active, onSelect: setActive,
        ariaLabel: "Shop", controlsId: "shop-section-panel",
      }),
      sdk.h("div", { id: "shop-section-panel", role: "tabpanel" },
        sdk.h("iframe", {
          title: section.label, src: section.route,
          sandbox: "allow-same-origin allow-scripts allow-forms allow-downloads",
          style: { width: "100%", minHeight: "65vh", border: 0 },
        })),
    );
  }

  sdk.registerTab({ kind: "shop-admin", title: "Shop", render: () => sdk.h(ShopPage) });
  sdk.registerNav({
    key: "shop-admin", label: "Shop", icon: "category",
    module: "shop-admin", replacesPlugin: "shop", sidebar: true,
  });
}
