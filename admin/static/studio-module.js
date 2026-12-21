export function init(sdk) {
  if (!sdk.SectionSubnav || !sdk.useState) {
    throw new Error("TonkaGoShop requires Studio section tabs");
  }
  const sections = [
    { key: "products", label: sdk.t("bundle.shop.Products"), icon: "category", route: "/admin/plugins/shop/products" },
    { key: "orders", label: sdk.t("bundle.shop.Orders"), icon: "view_list", route: "/admin/plugins/shop/orders" },
    { key: "reservations", label: sdk.t("bundle.shop.Reservations"), icon: "event", route: "/admin/plugins/shop/reservations" },
    { key: "shipping", label: sdk.t("bundle.shop.Shipping methods"), icon: "local_shipping", route: "/admin/plugins/shop/shipping" },
    { key: "discounts", label: sdk.t("bundle.shop.Discounts"), icon: "percent", route: "/admin/plugins/shop/discounts" },
    { key: "customers", label: sdk.t("bundle.shop.Customers"), icon: "people", route: "/admin/plugins/shop/customers" },
    { key: "payments", label: sdk.t("bundle.shop.Payments"), icon: "payment", route: "/admin/plugins/shop/payments" },
    { key: "currencies", label: sdk.t("bundle.shop.Currencies"), icon: "currency_exchange", route: "/admin/plugins/shop/currencies" },
    { key: "redemptions", label: sdk.t("bundle.shop.Redemptions"), icon: "confirmation_number", route: "/admin/plugins/shop/redemptions" },
  ];

  function ShopPage() {
    const [active, setActive] = sdk.useState("products");
    const section = sections.find((item) => item.key === active);
    return sdk.h(sdk.Fragment, null,
      sdk.h(sdk.SectionSubnav, {
        items: sections, activeKey: active, onSelect: setActive,
        ariaLabel: sdk.t("bundle.shop.Shop"), controlsId: "shop-section-panel",
      }),
      sdk.h("div", { id: "shop-section-panel", role: "tabpanel" },
        sdk.h("iframe", {
          title: section.label, src: section.route,
          sandbox: "allow-same-origin allow-scripts allow-forms allow-downloads",
          style: { width: "100%", minHeight: "65vh", border: 0 },
        })),
    );
  }

  sdk.registerTab({ kind: "shop-admin", title: sdk.t("bundle.shop.Shop"), render: () => sdk.h(ShopPage) });
  sdk.registerNav({
    key: "shop-admin", label: sdk.t("bundle.shop.Shop"), icon: "category",
    module: "shop-admin", replacesPlugin: "shop", sidebar: true,
  });
}
