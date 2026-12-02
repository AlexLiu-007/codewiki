"""每日对账任务：拉取支付网关流水，与本地发票逐笔比对。"""

import logging
import os
from datetime import datetime, timedelta

import requests

from app import Invoice, Session

log = logging.getLogger(__name__)

# 差异容忍度：小于该分值的差额视为舍入误差
TOLERANCE_CENTS = int(os.environ.get("RECONCILE_TOLERANCE_CENTS", "0"))


def fetch_settlements(day):
    """从支付网关拉取指定日期的结算流水。"""
    key = os.environ.get("STRIPE_KEY", "")
    resp = requests.get(
        "https://api.stripe.example/v1/settlements",
        headers={"Authorization": f"Bearer {key}"},
        params={"date": day.isoformat()},
        timeout=30,
    )
    resp.raise_for_status()
    return resp.json().get("data", [])


def reconcile_daily(days_back=1):
    """对账入口：由 cron 每晚触发一次。

    返回对账报告，包含已匹配、金额不符、网关缺失三类计数。
    """
    day = datetime.utcnow().date() - timedelta(days=days_back)
    settlements = fetch_settlements(day)
    by_ref = {s.get("reference"): s for s in settlements}

    session = Session()
    report = {"day": day.isoformat(), "matched": 0, "mismatched": [], "missing": []}
    try:
        issued = session.query(Invoice).filter_by(status="issued").all()
        for inv in issued:
            s = by_ref.get(str(inv.id))
            if s is None:
                report["missing"].append(inv.id)
                continue
            diff = abs(int(s.get("amount", 0)) - int(inv.amount_cents))
            if diff <= TOLERANCE_CENTS:
                report["matched"] += 1
            else:
                report["mismatched"].append({"invoice": inv.id, "diff_cents": diff})
    finally:
        session.close()

    log.info("对账完成 %s: %s", day, report)
    return report
