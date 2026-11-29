import { randomUUID } from "node:crypto";
import bodyParser from "body-parser";
import compression from "compression";
import express from "express";
import fileUpload from "express-fileupload";
import { isDebugMode } from "./lib/config.js";
import cors from "./lib/express/cors.js";
import jwt from "./lib/express/jwt.js";
import { debug, express as logger } from "./logger.js";
import mainRoutes from "./routes/main.js";
import { activationPending } from "./lib/update-activation.js";

/**
 * App
 */
const app = express();
app.use((req, res, next) => {
	if (!activationPending() || (req.method === "GET" && req.path === "/")) return next();
	res.set("Retry-After", "2");
	return res.status(503).json({ error: { code: 503, message: "Completing application replacement" } });
});
app.use(fileUpload());
app.use(bodyParser.json());
app.use(bodyParser.urlencoded({ extended: true }));

// Gzip
app.use(compression());

/**
 * General Logging, BEFORE routes
 */

app.disable("x-powered-by");
app.enable("trust proxy", ["loopback", "linklocal", "uniquelocal"]);
app.enable("strict routing");

// pretty print JSON when not live
if (isDebugMode()) {
	app.set("json spaces", 2);
}

// CORS for everything
app.use(cors);

// General security/cache related headers + server header
app.use((_, res, next) => {
	let x_frame_options = "DENY";

	if (typeof process.env.X_FRAME_OPTIONS !== "undefined" && process.env.X_FRAME_OPTIONS) {
		x_frame_options = process.env.X_FRAME_OPTIONS;
	}

	res.set({
		"X-XSS-Protection": "1; mode=block",
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy": "no-referrer",
		"X-Permitted-Cross-Domain-Policies": "none",
		"X-Frame-Options": x_frame_options,
		"Cache-Control": "no-cache, no-store, max-age=0, must-revalidate",
		Pragma: "no-cache",
		Expires: 0,
	});
	next();
});

app.use(jwt());
app.use("/", mainRoutes);

// production error handler
// no stacktraces leaked to user
app.use((err, req, res, _) => {
	const requestId = randomUUID();
	const isProxyHostRequest = /(?:^|\/)nginx\/proxy-hosts(?:\/|$)/.test(req.originalUrl?.split("?")[0] || "");
	const safeMessage = err.public
		? err.message
		: isProxyHostRequest
			? `Proxy host operation failed on the server. Check the application logs using reference ${requestId}.`
			: "Internal Error";
	const payload = {
		error: {
			code: err.status || 500,
			message: safeMessage,
			request_id: requestId,
		},
	};

	if (typeof err.message_i18n !== "undefined") {
		payload.error.message_i18n = err.message_i18n;
	}

	if (isDebugMode() && process.env.NPM_ALLOW_DEBUG_ERROR_DETAILS === "true") {
		payload.debug = {
			stack: typeof err.stack !== "undefined" && err.stack ? err.stack.split("\n") : null,
			previous: err.previous,
		};
	}

	if (isProxyHostRequest) {
		logger.warn(`Proxy host API error [${requestId}] ${req.method} ${req.originalUrl?.split("?")[0] || req.path}: ${err.message}`);
	}

	// Not every error is worth logging - but this is good for now until it gets annoying.
	if (typeof err.stack !== "undefined" && err.stack) {
		debug(logger, err.stack);
		if (typeof err.public === "undefined" || !err.public) {
			logger.warn(err.message);
		}
	}

	res.status(err.status || 500).send(payload);
});

export default app;
