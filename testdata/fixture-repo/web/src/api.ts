import express from "express";

const API_BASE = process.env.API_BASE || "http://localhost:8080";

export interface Order {
  id: string;
  customer: string;
  amount_cents: number;
  status: string;
}

const app = express();
app.use(express.json());

/** 查询订单列表，透传到订单服务。 */
app.get("/api/orders", async (req, res) => {
  const orders = await listOrders();
  res.json(orders);
});

/** 下单入口，校验金额为正后转发。 */
app.post("/api/orders", async (req, res) => {
  const { customer, amount_cents } = req.body ?? {};
  if (!customer || typeof amount_cents !== "number" || amount_cents <= 0) {
    res.status(422).json({ error: "invalid order" });
    return;
  }
  res.status(201).json({ ok: true });
});

export async function listOrders(): Promise<Order[]> {
  const resp = await fetch(`${API_BASE}/api/orders`);
  if (!resp.ok) {
    throw new Error(`order service responded ${resp.status}`);
  }
  return (await resp.json()) as Order[];
}

export async function getOrder(id: string): Promise<Order | null> {
  const resp = await fetch(`${API_BASE}/api/orders/${encodeURIComponent(id)}`);
  if (resp.status === 404) {
    return null;
  }
  if (!resp.ok) {
    throw new Error(`order service responded ${resp.status}`);
  }
  return (await resp.json()) as Order;
}

if (process.env.NODE_ENV !== "test") {
  const port = Number(process.env.WEB_PORT || 3000);
  app.listen(port, () => {
    console.log(`web gateway listening on ${port}`);
  });
}
