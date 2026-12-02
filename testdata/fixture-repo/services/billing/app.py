"""账单服务：把订单汇总成发票，并对账第三方支付流水。"""

import os

import requests
from flask import Flask, jsonify, request
from sqlalchemy import Column, DateTime, Integer, Numeric, String, create_engine
from sqlalchemy.orm import declarative_base, sessionmaker

Base = declarative_base()
app = Flask(__name__)

DATABASE_URL = os.environ["BILLING_DATABASE_URL"]
STRIPE_KEY = os.environ.get("STRIPE_KEY", "")
# 结算币种，默认人民币
CURRENCY = os.environ.get("BILLING_CURRENCY", "CNY")

engine = create_engine(DATABASE_URL)
Session = sessionmaker(bind=engine)


class Invoice(Base):
    """一张发票对应一个客户在一个账期内的应付总额。"""

    __tablename__ = "invoices"

    id = Column(Integer, primary_key=True)
    order_id = Column(String(64), nullable=False, index=True)
    customer = Column(String(128), nullable=False)
    amount_cents = Column(Numeric(14, 0), nullable=False)
    currency = Column(String(8), nullable=False, default="CNY")
    status = Column(String(32), nullable=False, default="draft")
    created_at = Column(DateTime, nullable=False)


@app.route("/api/invoices", methods=["GET"])
def list_invoices():
    """按状态过滤发票列表，默认只返回已开具的。"""
    status = request.args.get("status", "issued")
    session = Session()
    try:
        rows = session.query(Invoice).filter_by(status=status).all()
        return jsonify([serialize(r) for r in rows])
    finally:
        session.close()


@app.route("/api/invoices/<id>", methods=["POST"])
def issue_invoice(id):
    """把草稿发票置为已开具，并通知支付网关。"""
    session = Session()
    try:
        inv = session.query(Invoice).filter_by(id=id).one()
        if inv.status != "draft":
            return jsonify({"error": "invoice already issued"}), 409
        inv.status = "issued"
        session.commit()
        notify_gateway(inv)
        return jsonify(serialize(inv))
    finally:
        session.close()


def notify_gateway(inv):
    """调用支付网关登记待收款，失败不阻塞主流程。"""
    if not STRIPE_KEY:
        return None
    return requests.post(
        "https://api.stripe.example/v1/invoices",
        headers={"Authorization": f"Bearer {STRIPE_KEY}"},
        json={"reference": inv.id, "amount": int(inv.amount_cents)},
        timeout=5,
    )


def serialize(row):
    return {
        "id": row.id,
        "order_id": row.order_id,
        "customer": row.customer,
        "amount_cents": int(row.amount_cents),
        "currency": row.currency,
        "status": row.status,
    }


if __name__ == "__main__":
    app.run(host="0.0.0.0", port=int(os.environ.get("BILLING_PORT", "8081")))
