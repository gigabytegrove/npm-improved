import express from "express";
import jwtdecode from "../lib/express/jwt-decode.js";
import internalAuditLog from "../internal/audit-log.js";
import {
  configureInstanceSecurity,
  getInstanceSecurityStatus,
  applyInstanceSecurityPolicy,
  confirmInstanceSecurityActivation,
  setInstanceFirewallEnabled,
} from "../internal/instance-security.js";

const router = express.Router({ caseSensitive: true, strict: true, mergeParams: true });
router.use(jwtdecode());

router.get("/", async (_req, res, next) => {
  try {
    await res.locals.access.can("settings:get");
    res.status(200).json(await getInstanceSecurityStatus());
  } catch (error) { next(error); }
});

router.put("/", async (req, res, next) => {
  try {
    await res.locals.access.can("settings:update", "instance-security");
    const result = await configureInstanceSecurity(req.body);
    await internalAuditLog.add(res.locals.access, {
      action: "updated", object_type: "instance_security", object_id: 0,
      meta: { mode: result.config.mode, state: result.config.state,
        management_network_count: result.config.trustedNetworks.length,
        confirmation_required: Boolean(result.pendingUntil) },
    }).catch(() => {});
    res.status(200).json(result);
  } catch (error) {
    if (error instanceof RangeError) return res.status(400).json({ error: { code: 400, message: error.message } });
    if (error.message?.includes("Integrated firewall is unavailable")) {
      return res.status(409).json({ error: { code: 409, message: error.message } });
    }
    next(error);
  }
});

/**
 * Administrator-only, narrowly scoped master switch used by Settings and
 * System Health. It never silently enforces a default-deny policy on enable.
 */
router.put("/enabled", async (req, res, next) => {
  try {
    await res.locals.access.can("settings:update", "instance-security");
    if (!req.body || typeof req.body.enabled !== "boolean" ||
        Object.keys(req.body).length !== 1) {
      return res.status(400).json({ error: { code: 400, message: "Expected enabled: true or false." } });
    }
    const result = await setInstanceFirewallEnabled(req.body.enabled);
    await internalAuditLog.add(res.locals.access, {
      action: result.enabled ? "enabled" : "disabled",
      object_type: "instance_security", object_id: 0,
      meta: { enabled: result.enabled, state: result.state, enforced: result.enforced },
    }).catch(() => {});
    res.status(200).json(result);
  } catch (error) {
    if (error instanceof RangeError) {
      return res.status(400).json({ error: { code: 400, message: error.message } });
    }
    next(error);
  }
});

router.post("/confirm", async (_req, res, next) => {
  try {
    await res.locals.access.can("settings:update", "instance-security");
    const result = await confirmInstanceSecurityActivation();
    await internalAuditLog.add(res.locals.access, {
      action: "confirmed", object_type: "instance_security", object_id: 0,
      meta: { mode: result.config.mode, state: result.config.state },
    }).catch(() => {});
    res.status(200).json(result);
  } catch (error) {
    if (error instanceof RangeError) return res.status(409).json({ error: { code: 409, message: error.message } });
    next(error);
  }
});

router.post("/reconcile", async (_req, res, next) => {
  try {
    await res.locals.access.can("settings:update", "instance-security");
    await applyInstanceSecurityPolicy();
    res.status(200).json(await getInstanceSecurityStatus());
  } catch (error) { next(error); }
});

export default router;
