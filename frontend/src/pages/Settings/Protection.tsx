import { Field, Form, Formik } from "formik";
import { type ReactNode, useState } from "react";
import { Alert } from "react-bootstrap";
import { Button, Loading } from "src/components";
import { useSetSetting, useSetting } from "src/hooks";
import { showObjectSuccess } from "src/notifications";

const standardFields = [
	{ name: "standardRequestsPerSecond", label: "Sustained requests per second", defaultValue: 250, min: 1, max: 2000 },
	{ name: "standardBurst", label: "Additional burst requests", defaultValue: 750, min: 1, max: 5000 },
	{ name: "standardConnections", label: "Concurrent requests / connections", defaultValue: 128, min: 1, max: 1024 },
] as const;

const profiles = [
	{
		value: "off",
		label: "Off",
		details: "No global managed request or connection limits. Individual hosts can still opt into protection.",
	},
	{
		value: "standard",
		label: "Standard",
		details: "Adjustable per-source and per-host limits for normal public web applications.",
	},
	{
		value: "aggressive",
		label: "Aggressive",
		details: "Stricter policy: 10 requests/sec per source, burst 20, up to 15 concurrent connections.",
	},
];

export default function Protection() {
	const { data, isLoading, error } = useSetting("http-protection");
	const { mutate: setSetting } = useSetSetting();
	const [errorMsg, setErrorMsg] = useState<ReactNode | null>(null);
	const [isSubmitting, setIsSubmitting] = useState(false);

	if (isLoading) {
		return (
			<div className="card-body">
				<Loading noLogo />
			</div>
		);
	}

	if (error) {
		return (
			<div className="card-body">
				<Alert variant="danger">{error.message}</Alert>
			</div>
		);
	}

	const initialTrusted = Array.isArray(data?.meta?.trustedNetworks) ? data.meta.trustedNetworks.join("\n") : "";

	return (
		<Formik
			enableReinitialize
			initialValues={{
				profile: data?.value || "standard",
				trustedNetworks: initialTrusted,
				standardRequestsPerSecond: data?.meta?.standardRequestsPerSecond ?? 250,
				standardBurst: data?.meta?.standardBurst ?? 750,
				standardConnections: data?.meta?.standardConnections ?? 128,
			}}
			validate={(values) => {
				const errors: Record<string, string> = {};
				const lines = values.trustedNetworks
					.split(/\r?\n/)
					.map((line) => line.trim())
					.filter(Boolean);
				if (lines.length > 128) {
					errors.trustedNetworks = "No more than 128 trusted networks may be configured.";
				}
				for (const field of standardFields) {
					const value = values[field.name];
					if (!Number.isInteger(value) || value < field.min || value > field.max) {
						errors[field.name] = `Enter a whole number from ${field.min} to ${field.max}.`;
					}
				}
				return errors;
			}}
			onSubmit={(values, { setSubmitting }) => {
				if (isSubmitting) return;
				setIsSubmitting(true);
				setErrorMsg(null);

				const trustedNetworks = values.trustedNetworks
					.split(/\r?\n/)
					.map((line) => line.trim())
					.filter(Boolean);

				setSetting(
					{
						id: "http-protection",
						value: values.profile,
						meta: {
							trustedNetworks,
							standardRequestsPerSecond: values.standardRequestsPerSecond,
							standardBurst: values.standardBurst,
							standardConnections: values.standardConnections,
						},
					},
					{
						onError: (err: any) => setErrorMsg(err.message),
						onSuccess: () => showObjectSuccess("setting", "saved"),
						onSettled: () => {
							setIsSubmitting(false);
							setSubmitting(false);
						},
					},
				);
			}}
		>
			{({ values, errors, touched }) => (
				<Form>
					<div className="card-body">
						<Alert variant="danger" show={!!errorMsg} onClose={() => setErrorMsg(null)} dismissible>
							{errorMsg}
						</Alert>

						<h3 className="mb-1">HTTP Protection</h3>
						<p className="text-secondary">
							Managed application-layer protection for HTTP proxy, redirection, and 404 hosts.
						</p>

						<div className="mb-4">
							<label className="form-label" htmlFor="http-protection-profile">
								Global profile
							</label>
							<Field id="http-protection-profile" name="profile" as="select" className="form-select">
								{profiles.map((profile) => (
									<option value={profile.value} key={profile.value}>
										{profile.label}
									</option>
								))}
							</Field>
							<div className="text-secondary mt-2">
								{profiles.find((profile) => profile.value === values.profile)?.details}
							</div>
						</div>

						<fieldset className="mb-4">
							<legend className="h4">Standard profile limits</legend>
							<p className="text-secondary">
								Applies to inherited Standard and explicitly Standard hosts. Higher bursts support
								media libraries, camera dashboards and applications that load many assets together.
								Higher limits also permit more traffic from an abusive source.
							</p>
							<div className="row g-3">
								{standardFields.map((field) => (
									<div className="col-12 col-md-4" key={field.name}>
										<label className="form-label" htmlFor={field.name}>{field.label}</label>
										<Field id={field.name} name={field.name} type="number" min={field.min} max={field.max}
											step={1} required aria-invalid={!!errors[field.name]}
											aria-describedby={field.name + "-hint"}
											className={"form-control " + (errors[field.name] ? "is-invalid" : "")} />
										<div id={field.name + "-hint"} className="form-text">
											{errors[field.name] ? String(errors[field.name]) : `Default: ${field.defaultValue}; range: ${field.min}–${field.max}`}
										</div>
									</div>
								))}
							</div>
						</fieldset>

						<div className="mb-4">
							<label className="form-label" htmlFor="http-protection-trusted-networks">
								Trusted IPs and networks
							</label>
							<Field
								id="http-protection-trusted-networks"
								name="trustedNetworks"
								as="textarea"
								rows={7}
								className={"form-control " + (errors.trustedNetworks && touched.trustedNetworks ? "is-invalid" : "")}
								placeholder={"10.0.0.0/8\n192.168.1.50\n2001:db8::/32"}
							/>
							{errors.trustedNetworks && touched.trustedNetworks ? (
								<div className="invalid-feedback">{String(errors.trustedNetworks)}</div>
							) : null}
							<div className="text-secondary mt-2">
								One IPv4/IPv6 address or CIDR network per line. Trusted sources bypass managed rate and
								connection accounting. Loopback is always trusted.
							</div>
						</div>

						<Alert variant="warning" className="mb-0">
							This protects Nginx and upstream applications from request floods, excessive concurrent
							connections, and slow-client resource exhaustion. It does not replace upstream DDoS protection
							for attacks large enough to saturate your Internet connection.
						</Alert>
					</div>

					<div className="card-footer bg-transparent mt-auto">
						<div className="btn-list justify-content-end">
							<Button
								type="submit"
								actionType="primary"
								className="ms-auto bg-teal"
								isLoading={isSubmitting}
								disabled={isSubmitting}
							>
								Save
							</Button>
						</div>
					</div>
				</Form>
			)}
		</Formik>
	);
}
